package querying

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/internal/testdb"
	"github.com/skudra-go/ant/tests/conformance/fixture"
)

func TestConformanceValuesSource(t *testing.T) {
	testdb.ForEach(t, func(t *testing.T, target testdb.Target) {
		app := fixture.OpenAndSeed(t, target)
		ctx := t.Context()

		wanted := ant.Values(
			app,
			fixture.Wanted{Name: "alice", Rank: 1},
			fixture.Wanted{Name: "carol", Rank: 2},
		)

		listed, err := wanted.OrderBy(&fixture.Wanteds.Rank).All(ctx)
		require.NoError(t, err)
		require.Equal(t, "carol", listed[1].Name)

		found, err := ant.JoinSub(app.Users.OrderBy(&fixture.Users.Name), wanted, ant.EqCol(&fixture.Users.Name, &fixture.Wanteds.Name)).
			Select(func(u *fixture.User, w *fixture.Wanted) string { return u.Name }).
			All(ctx)
		require.NoError(t, err)
		require.Equal(t, []string{"alice", "carol"}, found)
	})
}

// Money is a type of its own over a decimal.
type Money struct{ decimal.Decimal }

// Limit holds a decimal in each form a row of Values can.
type Limit struct {
	ID     int64
	Plain  decimal.Decimal
	Null   decimal.NullDecimal
	Point  *decimal.Decimal
	Sized  decimal.Decimal
	Named  decimal.Decimal
	Embeds Money
}

func (Limit) Configure(b *ant.ModelBuilder[Limit]) {
	b.Column(&Limits.Sized).Precision(5, 2)
	b.Column(&Limits.Named).Type("numeric(5,2)")
	b.Column(&Limits.Embeds).Type("numeric(5,2)")
}

var Limits = ant.Fields[Limit]()

// A decimal in Values orders and compares as a number on every database. The
// drivers bind it as text, and with no cast 9 came after 100.
func TestConformanceValuesDecimals(t *testing.T) {
	testdb.ForEach(t, func(t *testing.T, target testdb.Target) {
		ctx := t.Context()
		db := fixture.OpenTickets(t, target)

		row := func(id int64, text string) Limit {
			d := decimal.RequireFromString(text)

			return Limit{
				ID:     id,
				Plain:  d,
				Null:   decimal.NewNullDecimal(d),
				Point:  &d,
				Sized:  d,
				Named:  d,
				Embeds: Money{d},
			}
		}

		limits := ant.Values(db, row(1, "100"), row(2, "9"), row(3, "10.5"))
		nine := row(0, "9")

		for name, c := range map[string]struct {
			above  ant.Cond
			column ant.Sort
		}{
			"plain":    {ant.Gt(&Limits.Plain, nine.Plain), ant.Col(&Limits.Plain).Asc()},
			"null":     {ant.Gt(&Limits.Null, nine.Null), ant.Col(&Limits.Null).Asc()},
			"pointer":  {ant.Gt(&Limits.Point, nine.Point), ant.Col(&Limits.Point).Asc()},
			"sized":    {ant.Gt(&Limits.Sized, nine.Sized), ant.Col(&Limits.Sized).Asc()},
			"named":    {ant.Gt(&Limits.Named, nine.Named), ant.Col(&Limits.Named).Asc()},
			"embedded": {ant.Gt(&Limits.Embeds, nine.Embeds), ant.Col(&Limits.Embeds).Asc()},
		} {
			t.Run(name, func(t *testing.T) {
				ordered, err := ant.Pluck(ctx, limits.Order(c.column), &Limits.ID)
				require.NoError(t, err)
				require.Equal(t, []int64{2, 3, 1}, ordered)

				above, err := ant.Pluck(ctx, limits.Where(c.above).OrderBy(&Limits.ID), &Limits.ID)
				require.NoError(t, err)
				require.Equal(t, []int64{1, 3}, above)
			})
		}

		highest, err := ant.MaxOf(ctx, limits, &Limits.Plain)
		require.NoError(t, err)
		require.Equal(t, "100", highest.String())

		// A NULL stays one, and what is read back is what was given.
		all, err := ant.Values(db, row(1, "10.5"), Limit{ID: 2}).OrderBy(&Limits.ID).All(ctx)
		require.NoError(t, err)
		require.Equal(t, "10.5", all[0].Plain.String())
		require.Equal(t, "10.5", all[0].Point.String())
		require.Nil(t, all[1].Point)
		require.False(t, all[1].Null.Valid)
	})
}
