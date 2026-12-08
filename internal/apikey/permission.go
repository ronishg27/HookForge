package apikey

type Permission string

const (
	PermissionEventsWrite Permission = "events:write"

	PermissionAPIKeysRead  Permission = "api_keys:read"
	PermissionAPIKeysWrite Permission = "api_keys:write"

	PermissionEndpointsRead  Permission = "endpoints:read"
	PermissionEndpointsWrite Permission = "endpoints:write"

	PermissionSubscriptionsRead  Permission = "subscriptions:read"
	PermissionSubscriptionsWrite Permission = "subscriptions:write"

	PermissionDeliveriesRead   Permission = "deliveries:read"
	PermissionDeliveriesReplay Permission = "deliveries:replay"
)

var supportedPermissions = map[Permission]struct{}{
	PermissionEventsWrite:  {},
	PermissionAPIKeysRead:  {},
	PermissionAPIKeysWrite: {},

	PermissionEndpointsRead:  {},
	PermissionEndpointsWrite: {},

	PermissionSubscriptionsRead:  {},
	PermissionSubscriptionsWrite: {},

	PermissionDeliveriesRead:   {},
	PermissionDeliveriesReplay: {},
}

func ValidatePermissions(permissions []Permission) error {
	seen := make(map[Permission]struct{}, len(permissions))

	for _, p := range permissions {
		if _, ok := supportedPermissions[p]; !ok {
			return ErrInvalidPermissions
		}

		if _, exists := seen[p]; exists {
			return ErrInvalidPermissions
		}

		seen[p] = struct{}{}
	}
	return nil
}

func permissionsToStrings(permissions []Permission) []string {
	values := make([]string, len(permissions))

	for i, p := range permissions {
		values[i] = string(p)
	}

	return values
}

func permissionsFromStrings(values []string) ([]Permission, error) {
	permissions := make([]Permission, len(values))

	for i, v := range values {
		permissions[i] = Permission(v)
	}

	if err := ValidatePermissions(permissions); err != nil {
		return nil, err
	}

	return permissions, nil
}

func AllPermissions() []Permission {
	return []Permission{
		PermissionEventsWrite,
		PermissionAPIKeysRead,
		PermissionAPIKeysWrite,
		PermissionEndpointsRead,
		PermissionEndpointsWrite,
		PermissionSubscriptionsRead,
		PermissionSubscriptionsWrite,
		PermissionDeliveriesRead,
		PermissionDeliveriesReplay,
	}
}
