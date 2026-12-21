package dto

type ErrorResponse struct {
	Error string `json:"error"`
}

func ErrorFromMessage(message string) ErrorResponse {
	return ErrorResponse{Error: message}
}

func MapError(err error) ErrorResponse {
	if err == nil {
		return ErrorResponse{}
	}
	return ErrorResponse{Error: err.Error()}
}
