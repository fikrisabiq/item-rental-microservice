package constants

type ItemStatusString string

const (
	ItemAvailableStatus   ItemStatusString = "Available"
	ItemRentedStatus      ItemStatusString = "Rented"
	ItemMaintenanceStatus ItemStatusString = "Maintenance"
)

func (s ItemStatusString) String() string {
	return string(s)
}
