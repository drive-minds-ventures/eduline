package telemetry

import "slices"

var clientOperations = []string{
	"document_upload", "contract_sign", "guardian_contract_sign", "chat_send",
	"chat_attachment", "push_registration", "guardian_reload",
}

var clientPlatforms = []string{"android", "ios", "web"}

func ValidClientFailure(operation, platform string) bool {
	return slices.Contains(clientOperations, operation) && slices.Contains(clientPlatforms, platform)
}
