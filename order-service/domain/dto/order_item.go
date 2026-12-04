package dto

type OrderItemRequest struct {
	OrderID  uint
	ItemID   string
	Quantity int
	Price    float64
}
