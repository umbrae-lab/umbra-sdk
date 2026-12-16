module github.com/Umbrae-Labs/umbra-sdk/umbra-cli

go 1.25.7

require (
	github.com/Umbrae-Labs/umbra-sdk/umbra-go v0.0.0
	github.com/zalando/go-keyring v0.2.6
	golang.org/x/mod v0.34.0
)

require (
	al.essio.dev/pkg/shellescape v1.5.1 // indirect
	github.com/danieljoos/wincred v1.2.2 // indirect
	github.com/godbus/dbus/v5 v5.1.0 // indirect
	golang.org/x/sys v0.26.0 // indirect
)

replace github.com/Umbrae-Labs/umbra-sdk/umbra-go => ../umbra-go
