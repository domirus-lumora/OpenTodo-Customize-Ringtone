module github.com/OpenTodoApp/opentodo/desktop

go 1.26.0

toolchain go1.27.5

require (
	github.com/OpenTodoApp/opentodo v0.0.0
	github.com/wailsapp/wails/v3 v3.2.0
	golang.org/x/sys v0.51.0
)

replace github.com/OpenTodoApp/opentodo => ..
