package authz

// Switch is one of the role switches of D-115: the Owner (or a Platform Owner)
// turns it off and on per restaurant. A switch that is off removes its
// capabilities from its role in that restaurant; it never adds one. Keys are
// stored, so they are never renamed.
type Switch struct {
	Key       string
	Role      string // the system role it limits
	DefaultOn bool   // without a stored setting
	// Available is false while nothing that the switch limits is built.
	Available    bool
	Capabilities []Capability
}

// Switches are the seven switches of D-115, in the order the screens show them.
// `menuly migrate up` stores them, and the view member_capabilities applies
// them to every read of a member's capabilities.
var Switches = []Switch{
	{Key: "manager.members", Role: "manager", DefaultOn: true, Available: true, Capabilities: []Capability{MembersManage}},
	{Key: "manager.details", Role: "manager", DefaultOn: true, Available: true, Capabilities: []Capability{ProfileContactsEdit}},
	{Key: "staff.prices", Role: "staff", DefaultOn: true, Available: true, Capabilities: []Capability{CatalogPriceUpdate}},
	{Key: "staff.availability", Role: "staff", DefaultOn: true, Available: true,
		Capabilities: []Capability{CatalogAvailabilityUpdate, CatalogUnavailableRuleUpdate}},
	{Key: "staff.orders", Role: "staff", DefaultOn: true, Available: true, Capabilities: []Capability{OrdersHandle}},
	{Key: "staff.bills", Role: "staff", DefaultOn: true},
	{Key: "staff.sales", Role: "staff"},
}
