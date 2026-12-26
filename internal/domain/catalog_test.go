package domain

import (
	"strings"
	"testing"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProductValidationWithJapaneseNames(t *testing.T) {
	p := Product{Name: strings.Repeat("椅", 100), Status: "draft", TaxRate: 8}
	require.NoError(t, p.Validate())
	p.Name += "子"
	assert.Error(t, p.Validate())
	p.Name = "椅子"
	p.Status = "invalid"
	assert.Error(t, p.Validate())
	p.Status = "on_sale"
	p.TaxRate = 9
	assert.Error(t, p.Validate())
}
func TestSKUNormalizationAndLimits(t *testing.T) {
	s := SKU{Code: " chair-01 ", Size: " M ", Color: " 青 ", PriceYen: 10000000}
	s.Normalize()
	assert.Equal(t, "CHAIR-01", s.Code)
	assert.Equal(t, "M", s.Size)
	assert.Equal(t, "青", s.Color)
	require.NoError(t, s.Validate())
	s.PriceYen++
	assert.Error(t, s.Validate())
	s.PriceYen = 0
	s.StockQuantity = -1
	assert.Error(t, s.Validate())
	s.StockQuantity = 0
	s.Code = "-INVALID"
	assert.Error(t, s.Validate())
}

func TestProductValidationReportsEveryField(t *testing.T) {
	valid := Product{Name: "椅子", Status: "draft", TaxRate: 10}
	for _, tc := range []struct {
		name   string
		mutate func(*Product)
		want   validation.Errors
	}{
		{"blank name", func(p *Product) { p.Name = " \u3000" }, validation.Errors{"name": ErrProductName}},
		{"long description", func(p *Product) { p.Description = strings.Repeat("あ", 2001) }, validation.Errors{"description": ErrProductDescription}},
		{"zero values", func(p *Product) { *p = Product{} }, validation.Errors{"name": ErrProductName, "status": ErrProductStatus, "tax_rate": ErrProductTax}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := valid
			tc.mutate(&p)
			assert.Equal(t, tc.want, p.Validate())
		})
	}
}

func TestSKUValidationReportsEveryField(t *testing.T) {
	require.NoError(t, SKU{Code: "A", Size: strings.Repeat("大", 30)}.Validate(), "zero price and stock are valid")
	err := SKU{Size: strings.Repeat("大", 31), Color: strings.Repeat("青", 31), PriceYen: -1, StockQuantity: -1}.Validate()
	var errs validation.Errors
	require.ErrorAs(t, err, &errs)
	require.Len(t, errs, 5)
	// Min と Max はエラーに params を付けるので、エラーコードで比べる。
	for field, want := range map[string]error{
		"code":           ErrSKUCode,
		"size":           ErrSKUSize,
		"color":          ErrSKUColor,
		"price_yen":      ErrSKUPrice,
		"stock_quantity": ErrSKUStock,
	} {
		assert.ErrorIs(t, errs[field], want, field)
	}
}
