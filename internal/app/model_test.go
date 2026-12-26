package app

import (
	"errors"
	"strings"
	"testing"

	"go-todo/internal/domain"
	"go-todo/internal/i18n"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateAdmin(t *testing.T) {
	const password = "test-password-123"
	newAdmin := Admin{Email: "admin@example.test", Role: "operator"}
	existing := Admin{ID: 1, Email: "admin@example.test", Role: "super_admin"}
	for _, tc := range []struct {
		name                   string
		target                 Admin
		password, confirmation string
		want                   error
	}{
		{"valid", newAdmin, password, password, nil},
		{"unchanged password", existing, "", "", nil},
		{"new admin needs a password", newAdmin, "", "", validation.Errors{"password": errPasswordLength}},
		{"password limit is in bytes", newAdmin, strings.Repeat("あ", 25), strings.Repeat("あ", 25), validation.Errors{"password": errPasswordLength}},
		{"mismatch", existing, password, "other", validation.Errors{"password_confirmation": errPasswordMismatch}},
		{"every field", Admin{Email: "invalid"}, "short", "", validation.Errors{"email": errEmail, "role": errRole, "password": errPasswordLength}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, validateAdmin(tc.target, tc.password, tc.confirmation))
		})
	}
}

func TestValidateSKUIncludesConversionErrors(t *testing.T) {
	conversion := errors.New("not an integer")
	require.NoError(t, validateSKU(SKU{Code: "A"}, nil, nil))
	assert.Equal(t, validation.Errors{"price_yen": domain.ErrSKUPrice, "stock_quantity": domain.ErrSKUStock}, validateSKU(SKU{Code: "A"}, conversion, conversion))
	assert.Equal(t, validation.Errors{"code": domain.ErrSKUCode, "price_yen": domain.ErrSKUPrice}, validateSKU(SKU{}, conversion, nil))
}

func TestValidationErrorCodesAreTranslated(t *testing.T) {
	bundle, err := i18n.NewBundle()
	require.NoError(t, err)
	for _, invalid := range []validation.Error{
		domain.ErrProductName, domain.ErrProductDescription, domain.ErrProductStatus, domain.ErrProductTax,
		domain.ErrSKUCode, domain.ErrSKUSize, domain.ErrSKUColor, domain.ErrSKUPrice, domain.ErrSKUStock,
		errEmail, errPasswordLength, errPasswordMismatch, errRole, errDuplicate,
	} {
		assert.Equal(t, invalid.Message(), bundle.For("ja").Message(invalid.Code()))
		assert.NotEqual(t, invalid.Code(), bundle.For("en").Message(invalid.Code()))
	}
}
