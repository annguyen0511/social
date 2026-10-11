package main

import (
	"encoding/json"
	"net/http"

	"github.com/annguyen0511/social/internal/model"
	"github.com/go-playground/validator/v10"
)

var Validate *validator.Validate

func init() {
	Validate = validator.New(validator.WithRequiredStructEnabled())

	// Registration validates by tag while profile updates validate by hand,
	// so the rule is registered here to keep both reading the same
	// definition. Two copies of it would drift, and the one that drifted
	// would let a username through that no mention can ever be parsed back
	// out of.
	//
	// Luồng đăng ký kiểm bằng tag còn luồng cập nhật profile kiểm bằng tay,
	// nên luật được đăng ký ở đây để cả hai cùng đọc một định nghĩa. Hai bản
	// sao của nó sẽ lệch nhau, và bản lệch sẽ cho lọt một username mà không
	// phép nhắc tên nào tách ngược ra được.
	err := Validate.RegisterValidation("username", func(field validator.FieldLevel) bool {
		return model.ValidUsername(field.Field().String())
	})
	// Only fails on an empty tag name or a nil function, both of which are
	// mistakes in this very file rather than anything that can happen at run
	// time. Carrying on would leave a `validate:"username"` tag silently
	// doing nothing.
	//
	// Chỉ hỏng khi tên tag rỗng hoặc hàm là nil, cả hai đều là lỗi viết sai
	// ngay trong file này chứ không phải thứ có thể xảy ra lúc chạy. Bỏ qua
	// sẽ khiến tag `validate:"username"` lặng lẽ không kiểm gì cả.
	if err != nil {
		panic(err)
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(data)
}

func readJSON(w http.ResponseWriter, r *http.Request, data any) error {
	maxBytes := 1 << 20 // 1MB
	r.Body = http.MaxBytesReader(w, r.Body, int64(maxBytes))

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(data)
}

// JSONError is the body of every error response. It lives at package level so
// the Swagger annotations can reference it.
type JSONError struct {
	Error   bool   `json:"error" example:"true"`
	Message string `json:"message" example:"not found"`
} //@name ErrorResponse

// Response is the envelope jsonResponse wraps successful payloads in. The
// server always sends Response[any]; swagger.go declares one named
// instantiation per payload so the docs show a named schema for each.
type Response[T any] struct {
	Status    string `json:"status" example:"OK"`
	Data      T      `json:"data"`
	IsSuccess bool   `json:"is_success" example:"true"`
	Message   string `json:"message,omitempty" example:"Success"`
}

func writeJSONError(w http.ResponseWriter, status int, message string) error {
	err := JSONError{
		Error:   true,
		Message: message,
	}
	return writeJSON(w, status, err)
}

func (app *application) jsonResponse(w http.ResponseWriter, r *http.Request, status int, data any, message string) error {
	resp := Response[any]{
		Status:    http.StatusText(status),
		Data:      data,
		IsSuccess: status >= 200 && status < 300,
		Message:   message,
	}
	if err := writeJSON(w, status, resp); err != nil {
		app.internalServerError(w, r, err)
		return err
	}
	return nil
}
