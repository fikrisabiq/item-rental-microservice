package services

import (
	"context"
	"fmt"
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
				return nil, err
			}
			userName = user.Name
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
	trimmedUUID := strings.TrimSpace(orderUUID)
	if _, err := uuid.Parse(trimmedUUID); err != nil {
		return nil, errOrder.ErrInvalidUUID
	}

	currentUser, err := authenticatedUser(ctx)
	if err != nil {
		return nil, err
	}

	order, err := o.repository.GetOrder().FindByUUID(ctx, trimmedUUID)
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
			return nil, err
		}
		userName = user.Name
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
				return nil, err
			}
			paymentLink = payment.PaymentLink
			invoiceLink = payment.InvoiceLink
		}

		orderLists = append(orderLists, dto.OrderByUserIDResponse{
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

		if itemData.Status != constants.ItemAvailableStatus.String() {
			return nil, errOrder.ErrItemNotAvailable
		}

		pricePerDay := itemData.PricePerDay.Float64()
		if pricePerDay <= 0 {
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

	if err = o.client.GetItem().AdjustStock(ctx, &dto.AdjustItemStockRequest{
		Action: "deduct",
		Items:  stockAdjustments,
	}); err != nil {
		return nil, err
	}

	err = o.repository.GetTx().Transaction(func(tx *gorm.DB) error {
		order, txErr = o.repository.GetOrder().Create(ctx, tx, &models.Order{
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

		expiredAt := time.Now().Add(1 * time.Hour)
		description := fmt.Sprintf("Pembayaran Sewa %s", strings.Join(itemNames, ", "))
		paymentResponse, txErr = o.client.GetPayment().CreatePaymentLink(ctx, &dto.PaymentRequest{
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
		if txErr != nil {
			return txErr
		}

		txErr = o.repository.GetOrder().Update(ctx, tx, &models.Order{
			PaymentID: paymentResponse.UUID,
		}, order.UUID)
		if txErr != nil {
			return txErr
		}

		return nil
	})
	if err != nil {
		restoreCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if restoreErr := o.client.GetItem().AdjustStock(restoreCtx, &dto.AdjustItemStockRequest{
			Action: "restore",
			Items:  stockAdjustments,
		}); restoreErr != nil {
			logrus.Errorf("failed to restore item stock after order creation failure: %v", restoreErr)
		}
		return nil, err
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

func (o *OrderService) mapPaymentStatusToOrder(request *dto.PaymentData) (constants.OrderStatus, *models.Order) {
	var (
		status constants.OrderStatus
		order  *models.Order
	)

	normalizedStatus := constants.PaymentStatusString(strings.ToLower(strings.TrimSpace(string(request.Status))))
	switch normalizedStatus {
	case constants.SettlementPaymentStatus:
		status = constants.PaymentSuccess
		order = &models.Order{
			IsPaid:    true,
			PaymentID: request.PaymentID,
			PaidAt:    request.PaidAt,
			Status:    status,
		}
	case constants.ExpirePaymentStatus:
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
		return nil
	}

	return o.repository.GetTx().Transaction(func(tx *gorm.DB) error {
		order, txErr := o.repository.GetOrder().FindByUUIDForUpdate(ctx, tx, request.OrderID.String())
		if txErr != nil {
			return txErr
		}

		// Never downgrade a paid order.
		if order.Status == constants.PaymentSuccess {
			return nil
		}

		// Expired orders only transition on a late settlement (never back to pending or duplicate expire).
		if order.Status == constants.Expired && status != constants.PaymentSuccess {
			return nil
		}

		statusChanged := order.Status != status

		if status == constants.Expired && order.Status != constants.Expired {
			orderItems, txErr := o.repository.GetOrderItem().FindByOrderIDWithTx(ctx, tx, order.ID)
			if txErr != nil {
				return txErr
			}
			adjustments := buildStockAdjustmentsFromOrderItems(orderItems)
			if len(adjustments) > 0 {
				if txErr = o.client.GetItem().AdjustStock(ctx, &dto.AdjustItemStockRequest{
					Action: "restore",
					Items:  adjustments,
				}); txErr != nil {
					return txErr
				}
			}
		} else if status == constants.PaymentSuccess && order.Status == constants.Expired {
			orderItems, txErr := o.repository.GetOrderItem().FindByOrderIDWithTx(ctx, tx, order.ID)
			if txErr != nil {
				return txErr
			}
			adjustments := buildStockAdjustmentsFromOrderItems(orderItems)
			if len(adjustments) > 0 {
				if txErr = o.client.GetItem().AdjustStock(ctx, &dto.AdjustItemStockRequest{
					Action: "deduct",
					Items:  adjustments,
				}); txErr != nil {
					return txErr
				}
			}
		}

		txErr = o.repository.GetOrder().Update(ctx, tx, body, request.OrderID)
		if txErr != nil {
			return txErr
		}

		if statusChanged {
			txErr = o.repository.GetOrderHistory().Create(ctx, tx, &dto.OrderHistoryRequest{
				Status:  status.GetStatusString(),
				OrderID: order.ID,
			})
			if txErr != nil {
				return txErr
			}
		}

		return nil
	})
}
