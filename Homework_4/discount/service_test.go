package discount

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePercent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		percent int
		wantErr error
	}{
		{name: "zero is valid", percent: 0},
		{name: "regular discount is valid", percent: 10},
		{name: "maximum discount is valid", percent: 100},
		{name: "negative discount is invalid", percent: -1, wantErr: ErrInvalidPercent},
		{name: "discount above maximum is invalid", percent: 101, wantErr: ErrInvalidPercent},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := ValidatePercent(testCase.percent)

			if testCase.wantErr == nil {
				require.NoError(t, err)
				return
			}

			require.ErrorIs(t, err, testCase.wantErr)
		})
	}
}

func TestApply(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		price   int
		percent int
		want    int
		wantErr error
	}{
		{name: "regular discount", price: 1000, percent: 10, want: 900},
		{name: "zero discount", price: 777, percent: 0, want: 777},
		{name: "full discount", price: 777, percent: 100, want: 0},
		{name: "negative price", price: -1, percent: 10, wantErr: ErrNegativePrice},
		{name: "negative discount", price: 1000, percent: -1, wantErr: ErrInvalidPercent},
		{name: "discount above maximum", price: 1000, percent: 101, wantErr: ErrInvalidPercent},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, err := Apply(testCase.price, testCase.percent)

			if testCase.wantErr == nil {
				require.NoError(t, err)
				assert.Equal(t, testCase.want, got)
				return
			}

			require.ErrorIs(t, err, testCase.wantErr)
		})
	}
}

func TestFinalPrice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		items   []Item
		want    int
		wantErr error
	}{
		{name: "empty item list", items: []Item{}, want: 0},
		{
			name: "several valid items",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
				{Price: 500, DiscountPercent: 0},
				{Price: 300, DiscountPercent: 100},
			},
			want: 1400,
		},
		{
			name: "item with invalid price",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
				{Price: -1, DiscountPercent: 0},
			},
			wantErr: ErrNegativePrice,
		},
		{
			name: "item with invalid discount",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
				{Price: 500, DiscountPercent: 101},
			},
			wantErr: ErrInvalidPercent,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, err := FinalPrice(testCase.items)

			if testCase.wantErr == nil {
				require.NoError(t, err)
				assert.Equal(t, testCase.want, got)
				return
			}

			require.ErrorIs(t, err, testCase.wantErr)
		})
	}
}
