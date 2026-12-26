package domain

import (
	"regexp"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

type Admin struct {
	ID          int64
	Email, Role string
}

type Product struct {
	ID                        int64
	Name, Description, Status string
	TaxRate                   int
}

type SKU struct {
	ID, ProductID           int64
	Code, Size, Color       string
	PriceYen, StockQuantity int64
}

// エラーコードは翻訳メッセージの ID を兼ねる。
var (
	ErrProductName        = validation.NewError("error.product_name", "商品名は1〜100文字で入力してください。")
	ErrProductDescription = validation.NewError("error.product_description", "説明は2000文字以内で入力してください。")
	ErrProductStatus      = validation.NewError("error.product_status", "商品ステータスが不正です。")
	ErrProductTax         = validation.NewError("error.product_tax", "税率は8%または10%を指定してください。")
	ErrSKUCode            = validation.NewError("error.sku_code", "SKUコードは50文字以内の英数字・ハイフンで入力してください（先頭は英数字）。")
	ErrSKUSize            = validation.NewError("error.sku_size", "サイズは30文字以内で入力してください。")
	ErrSKUColor           = validation.NewError("error.sku_color", "カラーは30文字以内で入力してください。")
	ErrSKUPrice           = validation.NewError("error.sku_price", "価格は0〜10,000,000円の整数で入力してください。")
	ErrSKUStock           = validation.NewError("error.sku_stock", "在庫は0以上の整数で入力してください。")
)

// notBlank は、Required が許す空白だけの文字列も拒否する。
func notBlank(blank error) validation.RuleFunc {
	return func(value any) error {
		if text, _ := value.(string); strings.TrimSpace(text) == "" {
			return blank
		}
		return nil
	}
}

// Validate は、フォームの項目名をキーにした validation.Errors を返す。
// In などのルールは空値を検証しないため、空値を拒否する項目には Required も付ける。
func (p Product) Validate() error {
	return validation.Errors{
		"name": validation.Validate(p.Name,
			validation.By(notBlank(ErrProductName)),
			validation.RuneLength(1, 100).ErrorObject(ErrProductName)),
		"description": validation.Validate(p.Description, validation.RuneLength(0, 2000).ErrorObject(ErrProductDescription)),
		"status": validation.Validate(p.Status,
			validation.Required.ErrorObject(ErrProductStatus),
			validation.In("draft", "on_sale", "discontinued").ErrorObject(ErrProductStatus)),
		"tax_rate": validation.Validate(p.TaxRate,
			validation.Required.ErrorObject(ErrProductTax),
			validation.In(8, 10).ErrorObject(ErrProductTax)),
	}.Filter()
}

var skuCode = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{0,49}$`)

func (s *SKU) Normalize() {
	s.Code = strings.ToUpper(strings.TrimSpace(s.Code))
	s.Size = strings.TrimSpace(s.Size)
	s.Color = strings.TrimSpace(s.Color)
}

// Validate は、フォームの項目名をキーにした validation.Errors を返す。
func (s SKU) Validate() error {
	return validation.Errors{
		"code": validation.Validate(s.Code,
			validation.Required.ErrorObject(ErrSKUCode),
			validation.Match(skuCode).ErrorObject(ErrSKUCode)),
		"size":  validation.Validate(s.Size, validation.RuneLength(0, 30).ErrorObject(ErrSKUSize)),
		"color": validation.Validate(s.Color, validation.RuneLength(0, 30).ErrorObject(ErrSKUColor)),
		"price_yen": validation.Validate(s.PriceYen,
			validation.Min(0).ErrorObject(ErrSKUPrice),
			validation.Max(10000000).ErrorObject(ErrSKUPrice)),
		"stock_quantity": validation.Validate(s.StockQuantity, validation.Min(0).ErrorObject(ErrSKUStock)),
	}.Filter()
}
