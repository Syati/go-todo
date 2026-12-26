package app

import (
	"net/mail"

	"go-todo/internal/domain"
	"go-todo/internal/store"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

type Admin = domain.Admin
type Product = domain.Product
type SKU = domain.SKU

func adminModel(row store.Admin) Admin { return Admin{ID: row.ID, Email: row.Email, Role: row.Role} }
func productModel(row store.CatalogProduct) Product {
	return Product{ID: row.ID, Name: row.Name, Description: row.Description, Status: row.Status, TaxRate: row.TaxRate}
}
func skuModel(row store.CatalogSku) SKU {
	return SKU{ID: row.ID, ProductID: row.ProductID, Code: row.Code, Size: row.Size, Color: row.Color, PriceYen: row.PriceYen, StockQuantity: row.StockQuantity}
}

// エラーコードは翻訳メッセージの ID を兼ねる。
var (
	errEmail            = validation.NewError("error.email_invalid", "メールアドレスを正しく入力してください。")
	errPasswordLength   = validation.NewError("error.password_length", "パスワードは12〜72バイトで入力してください。")
	errPasswordMismatch = validation.NewError("error.password_mismatch", "確認用パスワードが一致しません。")
	errRole             = validation.NewError("error.role_invalid", "権限が不正です。")
	errDuplicate        = validation.NewError("error.duplicate", "メールアドレス、SKUコード、またはサイズとカラーの組み合わせが重複しています。")
)

func validateEmail(email string) error {
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || len(email) > 254 {
		return errEmail
	}
	return nil
}

// bcrypt の上限は 72 バイトなので、文字数ではなくバイト数を検証する。
func validatePassword(password string) error {
	return validation.Validate(password,
		validation.Required.ErrorObject(errPasswordLength),
		validation.Length(12, 72).ErrorObject(errPasswordLength))
}

// validateAdmin は、フォームの項目名をキーにした validation.Errors を返す。
// 既存の管理者は、パスワードが空なら変更しない。
func validateAdmin(target Admin, password, confirmation string) error {
	errs := validation.Errors{
		"email": validateEmail(target.Email),
		"role": validation.Validate(target.Role,
			validation.Required.ErrorObject(errRole),
			validation.In("operator", "super_admin").ErrorObject(errRole)),
	}
	if target.ID == 0 || password != "" {
		errs["password"] = validatePassword(password)
		if errs["password"] == nil && password != confirmation {
			errs["password_confirmation"] = errPasswordMismatch
		}
	}
	return errs.Filter()
}
