package constants

type ItemStatusName string
type ItemStatus int

const (
	Available   ItemStatus = 100
	Rented      ItemStatus = 200
	Maintenance ItemStatus = 300

	AvailableString   ItemStatusName = "Available"
	RentedString      ItemStatusName = "Rented"
	MaintenanceString ItemStatusName = "Maintenance"
)

var mapItemStatusIntToString = map[ItemStatus]ItemStatusName{
	Available:   AvailableString,
	Rented:      RentedString,
	Maintenance: MaintenanceString,
}

var mapItemStatusStringToInt = map[ItemStatusName]ItemStatus{
	AvailableString:   Available,
	RentedString:      Rented,
	MaintenanceString: Maintenance,
}

func (s ItemStatus) GetStatusString() ItemStatusName {
	return mapItemStatusIntToString[s]
}

func (s ItemStatusName) GetStatusInt() (ItemStatus, bool) {
	status, ok := mapItemStatusStringToInt[s]
	return status, ok
}
