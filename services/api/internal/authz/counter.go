package authz

// CounterCapabilities are what Counter access adds to one Staff member (D-176):
// taking orders, also where the Staff switch for orders is off, and cancelling
// dishes like a Manager. `menuly migrate up` stores them, and the view
// member_capabilities adds them. The bill's rights join them with Bills and
// payments.
var CounterCapabilities = []Capability{OrdersHandle, OrdersCancel}
