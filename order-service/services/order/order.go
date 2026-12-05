package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"order-service/clients"
	clientItem "order-service/clients/item"
	clientPayment "order-service/clients/payment"
	clientUser "order-service/clients/user"
	"order-service/common/util"
	"order-service/constants"
	errConstant "order-service/constants/error"
	errOrder "order-service/constants/error/order"
	"order-service/domain/dto"
	"order-service/domain/models"
	"order-service/repositories"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type OrderService struct {
	repository repositories.IRepositoryRegistry
	client     clients.IClientRegistry
	txRunner   func(func(*gorm.DB) error) error
}

func (o *OrderService) runInTx(fn func(*gorm.DB) error) error {
	if o.txRunner != nil {
		return o.txRunner(fn)
	}
	return o.repository.GetTx().Transaction(fn)
}

func isPermanentStockReconciliationError(err error) bool {
	return errors.Is(err, errOrder.ErrItemOutOfStock) ||
		errors.Is(err, errOrder.ErrItemNotAvailable) ||
		errors.Is(err, errOrder.ErrItemNotFound)
}

type IOrderService interface {
	GetAllWithPagination(context.Context, *dto.OrderRequestParam) (*util.PaginationResult, error)
	GetByUUID(context.Context, string) (*dto.OrderResponse, error)
	GetOrderByUserID(context.Context) ([]dto.OrderByUserIDResponse, error)
	Create(context.Context, *dto.OrderRequest) (*dto.OrderResponse, error)
	HandlePayment(context.Context, *dto.PaymentData) error
}

func NewOrderService(repository repositories.IRepositoryRegistry, client clients.IClientRegistry) IOrderService {
	return &OrderService{repository: repository, client: client}
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func authenticatedUser(ctx context.Context) (*clientUser.UserData, error) {
	user, ok := ctx.Value(constants.User).(*clientUser.UserData)
	if !ok || user == nil {
		return nil, errConstant.ErrUnauthorized
	}
	return user, nil
}

func isAdmin(user *clientUser.UserData) bool {
	return user != nil && strings.EqualFold(user.Role, constants.Admin)
}

func (o *OrderService) GetAllWithPagination(ctx context.Context, param *dto.OrderRequestParam) (*util.PaginationResult, error) {
	currentUser, err := authenticatedUser(ctx)
	if err != nil {
		return nil, err
	}

	userIDFilter := ""
	if !isAdmin(currentUser) {
		userIDFilter = currentUser.UUID.String()
	}

	orders, total, err := o.repository.GetOrder().FindAllWithPagination(ctx, param, userIDFilter)
	if err != nil {
		return nil, err
	}

	userNameCache := map[uuid.UUID]string{
		currentUser.UUID: currentUser.Name,
	}
	orderResults := make([]dto.OrderResponse, 0, len(orders))
	for _, order := range orders {
		userName, cached := userNameCache[order.UserID]
		if !cached {
			user, err := o.client.GetUser().GetUserByUUID(ctx, order.UserID)
			if err != nil {
				logrus.Warnf("failed to fetch user %s for order %s: %v", order.UserID, order.UUID, err)
				userName = ""
			} else {
				userName = user.Name
			}
			userNameCache[order.UserID] = userName
		}
		orderResults = append(orderResults, dto.OrderResponse{
			UUID:      order.UUID,
			Code:      order.Code,
			UserName:  userName,
			Amount:    order.Amount,
			Status:    order.Status.GetStatusString(),
			OrderDate: order.Date,
			CreatedAt: derefTime(order.CreatedAt),
			UpdatedAt: derefTime(order.UpdatedAt),
		})
	}

	paginationParam := util.PaginationParam{
		Page:  param.Page,
		Limit: param.Limit,
		Count: total,
		Data:  orderResults,
	}

	response := util.GeneratePagination(paginationParam)
	return &response, nil
}

func (o *OrderService) GetByUUID(ctx context.Context, orderUUID string) (*dto.OrderResponse, error) {
	parsedUUID, err := uuid.Parse(strings.TrimSpace(orderUUID))
	if err != nil {
		return nil, errOrder.ErrInvalidUUID
	}
	canonicalUUID := parsedUUID.String()

	currentUser, err := authenticatedUser(ctx)
	if err != nil {
		return nil, err
	}

	order, err := o.repository.GetOrder().FindByUUID(ctx, canonicalUUID)
	if err != nil {
		return nil, err
	}

	if !isAdmin(currentUser) && order.UserID != currentUser.UUID {
		return nil, errConstant.ErrForbidden
	}

	userName := currentUser.Name
	if order.UserID != currentUser.UUID {
		user, err := o.client.GetUser().GetUserByUUID(ctx, order.UserID)
		if err != nil {
			logrus.Warnf("failed to fetch user %s for order %s: %v", order.UserID, order.UUID, err)
			userName = ""
		} else {
			userName = user.Name
		}
	}

	response := dto.OrderResponse{
		UUID:      order.UUID,
		Code:      order.Code,
		UserName:  userName,
		Amount:    order.Amount,
		Status:    order.Status.GetStatusString(),
		OrderDate: order.Date,
		CreatedAt: derefTime(order.CreatedAt),
		UpdatedAt: derefTime(order.UpdatedAt),
	}
	return &response, nil
}

func (o *OrderService) GetOrderByUserID(ctx context.Context) ([]dto.OrderByUserIDResponse, error) {
	user, err := authenticatedUser(ctx)
	if err != nil {
		return nil, err
	}

	orders, err := o.repository.GetOrder().FindByUserID(ctx, user.UUID.String())
	if err != nil {
		return nil, err
	}

	orderLists := make([]dto.OrderByUserIDResponse, 0, len(orders))
	for _, item := range orders {
		var (
			paymentLink string
			invoiceLink *string
		)
		if item.PaymentID != uuid.Nil {
			payment, err := o.client.GetPayment().GetPaymentByUUID(ctx, item.PaymentID)
			if err != nil {
				logrus.Warnf("failed to fetch payment %s for order %s: %v", item.PaymentID, item.UUID, err)
			} else {
				paymentLink = payment.PaymentLink
				invoiceLink = payment.InvoiceLink
			}
		}

		orderLists = append(orderLists, dto.OrderByUserIDResponse{
			UUID:        item.UUID,
			Code:        item.Code,
			Amount:      util.RupiahFormat(&item.Amount),
			Status:      item.Status.GetStatusString(),
			OrderDate:   item.Date.Format(time.DateOnly),
			PaymentLink: paymentLink,
			InvoiceLink: invoiceLink,
		})
	}
	return orderLists, nil
}

func (o *OrderService) Create(ctx context.Context, request *dto.OrderRequest) (*dto.OrderResponse, error) {
	user, err := authenticatedUser(ctx)
	if err != nil {
		return nil, err
	}

	var (
		order           *models.Order
		txErr           error
		itemData        *clientItem.ItemData
		paymentResponse *clientPayment.PaymentData
		totalAmount     float64
	)

	rentalDays := request.RentalDays
	if rentalDays <= 0 {
		rentalDays = 1
	}

	itemQuantities := make(map[uuid.UUID]int, len(request.ItemIDs))
	uniqueItemIDs := make([]uuid.UUID, 0, len(request.ItemIDs))
	for _, rawItemID := range request.ItemIDs {
		parsedID, parseErr := uuid.Parse(strings.TrimSpace(rawItemID))
		if parseErr != nil {
			return nil, errOrder.ErrInvalidUUID
		}
		if _, exists := itemQuantities[parsedID]; !exists {
			uniqueItemIDs = append(uniqueItemIDs, parsedID)
		}
		itemQuantities[parsedID]++
	}

	orderItems := make([]models.OrderItem, 0, len(uniqueItemIDs))
	paymentItemDetails := make([]dto.ItemDetails, 0, len(uniqueItemIDs))
	stockAdjustments := make([]dto.ItemStockAdjustment, 0, len(uniqueItemIDs))
	itemNames := make([]string, 0, len(uniqueItemIDs))

	for _, itemUUID := range uniqueItemIDs {
		itemData, err = o.client.GetItem().GetItemByUUID(ctx, itemUUID)
		if err != nil {
			return nil, err
		}

		if !strings.EqualFold(strings.TrimSpace(itemData.Status), constants.ItemAvailableStatus.String()) {
			return nil, errOrder.ErrItemNotAvailable
		}

		pricePerDay := itemData.PricePerDay.Float64()
		if math.IsNaN(pricePerDay) || math.IsInf(pricePerDay, 0) || pricePerDay <= 0 {
			return nil, errOrder.ErrItemNotAvailable
		}

		qty := itemQuantities[itemUUID]
		if itemData.Stock < qty {
			return nil, errOrder.ErrItemOutOfStock
		}

		unitPrice := pricePerDay * float64(rentalDays)
		lineTotal := unitPrice * float64(qty)
		totalAmount += lineTotal

		orderItems = append(orderItems, models.OrderItem{
			ItemID:   itemUUID,
			Quantity: qty,
			Price:    unitPrice,
		})
		paymentItemDetails = append(paymentItemDetails, dto.ItemDetails{
			ID:       itemUUID,
			Name:     itemData.Name,
			Amount:   unitPrice,
			Quantity: qty,
		})
		stockAdjustments = append(stockAdjustments, dto.ItemStockAdjustment{
			ItemID:   itemUUID.String(),
			Quantity: qty,
		})
		itemNames = append(itemNames, itemData.Name)
	}

	orderUUID := uuid.New()
	deductKey := fmt.Sprintf("order:%s:create:deduct", orderUUID)
	if err = o.client.GetItem().AdjustStock(ctx, &dto.AdjustItemStockRequest{
		IdempotencyKey: deductKey,
		Action:         "deduct",
		Items:          stockAdjustments,
	}); err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			logrus.Errorf("ambiguous stock deduction failure for key %s (manual reconciliation check required): %v", deductKey, err)
		}
		return nil, err
	}

	err = o.repository.GetTx().Transaction(func(tx *gorm.DB) error {
		order, txErr = o.repository.GetOrder().Create(ctx, tx, &models.Order{
			UUID:   orderUUID,
			UserID: user.UUID,
			Amount: totalAmount,
			Date:   time.Now(),
			Status: constants.Pending,
			IsPaid: false,
		})
		if txErr != nil {
			return txErr
		}

		for idx := range orderItems {
			orderItems[idx].OrderID = order.ID
		}

		txErr = o.repository.GetOrderItem().Create(ctx, tx, orderItems)
		if txErr != nil {
			return txErr
		}

		txErr = o.repository.GetOrderHistory().Create(ctx, tx, &dto.OrderHistoryRequest{
			Status:  constants.Pending.GetStatusString(),
			OrderID: order.ID,
		})
		if txErr != nil {
			return txErr
		}

		return nil
	})
	if err != nil {
		restoreCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if restoreErr := o.restoreStockWithRetry(restoreCtx, orderUUID, stockAdjustments); restoreErr != nil {
			logrus.Errorf("failed to restore item stock after order creation failure for order %s (manual reconciliation required): %v",
				orderUUID, restoreErr)
		}
		return nil, err
	}

	expiredAt := time.Now().Add(1 * time.Hour)
	description := truncateRunes(fmt.Sprintf("Pembayaran Sewa %s", strings.Join(itemNames, ", ")), 255)
	paymentResponse, err = o.client.GetPayment().CreatePaymentLink(ctx, &dto.PaymentRequest{
		OrderID:     order.UUID,
		ExpiredAt:   expiredAt,
		Amount:      totalAmount,
		Description: description,
		CustomerDetail: dto.CustomerDetail{
			Name:  user.Name,
			Email: user.Email,
			Phone: user.PhoneNumber,
		},
		ItemDetails: paymentItemDetails,
	})
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()

		var shouldRestore bool
		if txCleanupErr := o.runInTx(func(tx *gorm.DB) error {
			lockedOrder, lockErr := o.repository.GetOrder().FindByUUIDForUpdate(cleanupCtx, tx, order.UUID.String())
			if lockErr != nil {
				return lockErr
			}

			// Do not overwrite an order already transitioned (e.g., paid via Kafka callback during timeout).
			if lockedOrder.Status != constants.Pending {
				logrus.Warnf("skipping create cleanup for order %s: status already transitioned to %s",
					order.UUID, lockedOrder.Status.GetStatusString())
				return nil
			}

			shouldRestore = !lockedOrder.StockRestored
			if updateErr := o.repository.GetOrder().UpdateFields(cleanupCtx, tx, map[string]any{
				"status": constants.Expired,
			}, order.UUID); updateErr != nil {
				return updateErr
			}
			return o.repository.GetOrderHistory().Create(cleanupCtx, tx, &dto.OrderHistoryRequest{
				Status:  constants.Expired.GetStatusString(),
				OrderID: lockedOrder.ID,
			})
		}); txCleanupErr != nil {
			logrus.Errorf("failed to mark order %s expired after payment creation failure: %v", order.UUID, txCleanupErr)
		}

		// Execute external HTTP stock restore outside DB transaction to avoid holding row locks/connections.
		if shouldRestore {
			if restoreErr := o.restoreStockWithRetry(cleanupCtx, order.UUID, stockAdjustments); restoreErr != nil {
				logrus.Errorf("failed to restore item stock after payment link creation failure for order %s (manual reconciliation required): %v",
					order.UUID, restoreErr)
			} else if markErr := o.runInTx(func(tx *gorm.DB) error {
				lockedOrder, lockErr := o.repository.GetOrder().FindByUUIDForUpdate(cleanupCtx, tx, order.UUID.String())
				if lockErr != nil {
					return lockErr
				}
				if lockedOrder.Status != constants.Expired {
					logrus.Warnf("order %s transitioned to %s during cleanup restore; keeping stock_restored=%v",
						order.UUID, lockedOrder.Status.GetStatusString(), lockedOrder.StockRestored)
					return nil
				}
				return o.repository.GetOrder().UpdateFields(cleanupCtx, tx, map[string]any{
					"stock_restored": true,
				}, order.UUID)
			}); markErr != nil {
				logrus.Errorf("failed to persist stock_restored=true for order %s: %v", order.UUID, markErr)
			}
		}

		return nil, err
	}

	if updateErr := o.persistPaymentIDWithRetry(ctx, order.UUID, paymentResponse.UUID); updateErr != nil {
		// Payment link is already active and stock is deducted; Kafka payment callbacks will backfill payment_id.
		logrus.Errorf("CRITICAL: failed to save payment ID %s for order %s after retries (will be backfilled by payment callback): %v",
			paymentResponse.UUID, order.UUID, updateErr)
	}

	response := dto.OrderResponse{
		UUID:        order.UUID,
		Code:        order.Code,
		UserName:    user.Name,
		Amount:      order.Amount,
		Status:      order.Status.GetStatusString(),
		OrderDate:   order.Date,
		PaymentLink: paymentResponse.PaymentLink,
		CreatedAt:   derefTime(order.CreatedAt),
		UpdatedAt:   derefTime(order.UpdatedAt),
	}
	return &response, nil
}

func (o *OrderService) restoreStockWithRetry(
	ctx context.Context,
	orderUUID uuid.UUID,
	items []dto.ItemStockAdjustment,
) error {
	req := &dto.AdjustItemStockRequest{
		IdempotencyKey: fmt.Sprintf("order:%s:restore", orderUUID),
		Action:         "restore",
		Items:          items,
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			delay := time.Duration(attempt) * 150 * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
		lastErr = o.client.GetItem().AdjustStock(ctx, req)
		if lastErr == nil || isPermanentStockReconciliationError(lastErr) {
			return lastErr
		}
	}
	return lastErr
}

func (o *OrderService) persistPaymentIDWithRetry(
	ctx context.Context,
	orderUUID uuid.UUID,
	paymentID uuid.UUID,
) error {
	var lastErr error
	baseCtx := context.WithoutCancel(ctx)
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 150 * time.Millisecond)
		}
		persistCtx, cancel := context.WithTimeout(baseCtx, 5*time.Second)
		lastErr = o.repository.GetOrder().UpdateFields(persistCtx, nil, map[string]any{
			"payment_id": paymentID,
		}, orderUUID)
		cancel()
		if lastErr == nil {
			return nil
		}
	}
	return lastErr
}

func (o *OrderService) mapPaymentStatusToOrder(request *dto.PaymentData) (constants.OrderStatus, *models.Order) {
	var (
		status constants.OrderStatus
		order  *models.Order
	)

	normalizedStatus := constants.PaymentStatusString(strings.ToLower(strings.TrimSpace(string(request.Status))))
	switch normalizedStatus {
	case constants.SettlementPaymentStatus, "capture":
		paidAt := request.PaidAt
		if paidAt == nil {
			now := time.Now().UTC()
			paidAt = &now
		}
		status = constants.PaymentSuccess
		order = &models.Order{
			IsPaid:    true,
			PaymentID: request.PaymentID,
			PaidAt:    paidAt,
			Status:    status,
		}
	case constants.ExpirePaymentStatus, "cancel", "deny", "failure":
		status = constants.Expired
		order = &models.Order{
			IsPaid:    false,
			PaymentID: request.PaymentID,
			Status:    status,
		}
	case constants.PendingPaymentStatus:
		status = constants.PendingPayment
		order = &models.Order{
			IsPaid:    false,
			PaymentID: request.PaymentID,
			Status:    status,
		}
	}
	return status, order
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func buildStockAdjustmentsFromOrderItems(orderItems []models.OrderItem) []dto.ItemStockAdjustment {
	adjustments := make([]dto.ItemStockAdjustment, 0, len(orderItems))
	for _, item := range orderItems {
		if item.Quantity <= 0 {
			continue
		}
		adjustments = append(adjustments, dto.ItemStockAdjustment{
			ItemID:   item.ItemID.String(),
			Quantity: item.Quantity,
		})
	}
	return adjustments
}

func (o *OrderService) HandlePayment(ctx context.Context, request *dto.PaymentData) error {
	if request == nil || request.OrderID == uuid.Nil {
		return errOrder.ErrInvalidUUID
	}

	status, body := o.mapPaymentStatusToOrder(request)
	if body == nil {
		logrus.Warnf("ignoring unsupported payment status %q for order %s", request.Status, request.OrderID)
		return nil
	}

	var (
		stockAction    string
		idempotencyKey string
		adjustments    []dto.ItemStockAdjustment
		skipUpdate     bool
	)

	// Phase 1 (short tx): inspect order under FOR UPDATE and collect stock adjustment plan without performing HTTP I/O.
	if err := o.runInTx(func(tx *gorm.DB) error {
		order, txErr := o.repository.GetOrder().FindByUUIDForUpdate(ctx, tx, request.OrderID.String())
		if txErr != nil {
			return txErr
		}

		if order.Status == constants.PaymentSuccess {
			if status == constants.PaymentSuccess && order.StockRestored {
				stockAction = "deduct"
				idempotencyKey = fmt.Sprintf("order:%s:settlement:deduct", request.OrderID)
			} else {
				skipUpdate = true
				return nil
			}
		} else if order.Status == constants.Expired && status != constants.PaymentSuccess {
			if status == constants.Expired && !order.StockRestored {
				stockAction = "restore"
				idempotencyKey = fmt.Sprintf("order:%s:restore", request.OrderID)
			} else {
				skipUpdate = true
				return nil
			}
		} else if status == constants.Expired && !order.StockRestored {
			stockAction = "restore"
			idempotencyKey = fmt.Sprintf("order:%s:restore", request.OrderID)
		} else if status == constants.PaymentSuccess && order.StockRestored {
			stockAction = "deduct"
			idempotencyKey = fmt.Sprintf("order:%s:settlement:deduct", request.OrderID)
		}

		if stockAction != "" {
			orderItems, itemErr := o.repository.GetOrderItem().FindByOrderIDWithTx(ctx, tx, order.ID)
			if itemErr != nil {
				return itemErr
			}
			adjustments = buildStockAdjustmentsFromOrderItems(orderItems)
		}
		return nil
	}); err != nil {
		return err
	}

	if skipUpdate {
		return nil
	}

	// Phase 2 (no DB lock held): call item-service for stock adjustment.
	stockAdjusted := false
	if stockAction != "" && len(adjustments) > 0 {
		stockCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		adjErr := o.client.GetItem().AdjustStock(stockCtx, &dto.AdjustItemStockRequest{
			IdempotencyKey: idempotencyKey,
			Action:         stockAction,
			Items:          adjustments,
		})
		cancel()
		if adjErr != nil {
			if !isPermanentStockReconciliationError(adjErr) {
				logrus.Errorf("stock %s transiently failed for order %s, retrying: %v",
					stockAction, request.OrderID, adjErr)
				return adjErr
			}
			logrus.Errorf("stock %s conflict for order %s; persisting payment status %s for manual reconciliation: %v",
				stockAction, request.OrderID, status.GetStatusString(), adjErr)
		} else {
			stockAdjusted = true
		}
	}

	// Phase 3 (short tx): re-lock order and persist final status/stock_restored state.
	return o.runInTx(func(tx *gorm.DB) error {
		order, txErr := o.repository.GetOrder().FindByUUIDForUpdate(ctx, tx, request.OrderID.String())
		if txErr != nil {
			return txErr
		}

		if order.Status == constants.PaymentSuccess {
			if status == constants.PaymentSuccess && order.StockRestored && stockAction == "deduct" && stockAdjusted {
				return o.repository.GetOrder().UpdateFields(ctx, tx, map[string]any{
					"stock_restored": false,
				}, request.OrderID)
			}
			return nil
		}

		if order.Status == constants.Expired && status != constants.PaymentSuccess {
			if status == constants.Expired && !order.StockRestored && stockAction == "restore" && stockAdjusted {
				return o.repository.GetOrder().UpdateFields(ctx, tx, map[string]any{
					"stock_restored": true,
				}, request.OrderID)
			}
			return nil
		}

		statusChanged := order.Status != status
		stockRestored := order.StockRestored
		if stockAdjusted {
			if stockAction == "restore" {
				stockRestored = true
			} else if stockAction == "deduct" {
				stockRestored = false
			}
		}

		fields := map[string]any{
			"status":         body.Status,
			"is_paid":        body.IsPaid,
			"stock_restored": stockRestored,
		}
		if body.PaymentID != uuid.Nil {
			fields["payment_id"] = body.PaymentID
		}
		if body.PaidAt != nil {
			fields["paid_at"] = body.PaidAt
		}

		if txErr = o.repository.GetOrder().UpdateFields(ctx, tx, fields, request.OrderID); txErr != nil {
			return txErr
		}

		if statusChanged {
			if txErr = o.repository.GetOrderHistory().Create(ctx, tx, &dto.OrderHistoryRequest{
				Status:  status.GetStatusString(),
				OrderID: order.ID,
			}); txErr != nil {
				return txErr
			}
		}

		return nil
	})
}
