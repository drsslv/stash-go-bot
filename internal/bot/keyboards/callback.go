package keyboards

import "strings"

const (
	ActConfirmName = "cn"
	ActLang        = "lg"
	ActStashMenu   = "sm"
)

const (
	MenuMain     = "main"
	MenuProfile  = "profile"
	MenuSettings = "settings"
	MenuLanguage = "lang"
	MenuSetName  = "setname"
)

func Data(action string, args ...string) string {
	return strings.Join(append([]string{action}, args...), ":")
}

func Parse(data string) (action string, args []string) {
	parts := strings.Split(data, ":")
	return parts[0], parts[1:]
}
