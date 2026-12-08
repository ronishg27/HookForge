package apikey

import "testing"

func TestValidatePermissions(t *testing.T) {
	tests := []struct {
		name        string
		permissions []Permission
		wantErr     bool
	}{
		{
			name:        "valid permissions",
			permissions: []Permission{PermissionEventsWrite, PermissionAPIKeysRead},
		},
		{
			name: "valid endpoint and subscription permissions",
			permissions: []Permission{
				PermissionEndpointsRead,
				PermissionEndpointsWrite,
				PermissionSubscriptionsRead,
				PermissionSubscriptionsWrite,
			},
		},
		{
			name: "valid delivery permissions",
			permissions: []Permission{
				PermissionDeliveriesRead,
				PermissionDeliveriesReplay,
			},
		},
		{
			name: "empty permissions",
		},
		{
			name:        "unsupported permission",
			permissions: []Permission{"unknown:permission"},
			wantErr:     true,
		},
		{
			name:        "duplicate permissions",
			permissions: []Permission{PermissionEventsWrite, PermissionEventsWrite},
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePermissions(tt.permissions)

			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidatePermissions() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
