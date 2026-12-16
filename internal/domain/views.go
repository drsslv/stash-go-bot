package domain

// Entry is one line of a location view: either a child location (with its content counts) or an item.
type Entry struct {
	Location  *Location
	Item      *Item
	Locations int // child locations inside Location
	Items     int // items directly inside Location
}

type LocationView struct {
	Location Location
	Path     []Location // root first, ends with Location
	Entries  []Entry    // locations by name, then items by name
	Role     Role
}

type ItemView struct {
	Item Item
	Path []Location // root → the item's location
	Role Role
}

type SearchHit struct {
	Item Item
	Path []Location // root → the item's location
}

type SearchResult struct {
	Hits  []SearchHit
	Total int // all matches, may exceed len(Hits)
}

type AddressSummary struct {
	Address Location
	Role    Role
	Status  Status
}

type JoinRequest struct {
	AddressID   int64
	AddressName string
	Owner       MemberInfo
	Requester   MemberInfo
}
