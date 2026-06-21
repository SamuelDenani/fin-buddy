package installment

import (
	"fmt"

	"github.com/SamuelDenani/fin-buddy/internal/money"
)

// Split distributes total across n parcels: base = total/n, rem = total%n, and
// the first rem parcels get base+1. The parcels always sum to exactly total.
func Split(total money.Money, n int) []money.Money {
	if n < 1 {
		return nil
	}
	base := total / money.Money(n)
	rem := int(total % money.Money(n))
	out := make([]money.Money, n)
	for i := range out {
		out[i] = base
		if i < rem {
			out[i]++
		}
	}
	return out
}

// RedistributeUnpaid recomputes the nUnpaid parcels so that, together with the
// already-paid parcels, they still sum to total. Paid parcels are preserved;
// only the unpaid set absorbs any change in total or parcel count.
func RedistributeUnpaid(total money.Money, paid []money.Money, nUnpaid int) ([]money.Money, error) {
	var paidSum money.Money
	for _, p := range paid {
		paidSum += p
	}
	remaining := total - paidSum
	if remaining < 0 {
		return nil, fmt.Errorf("paid parcels (%s) exceed total (%s)", paidSum, total)
	}
	if nUnpaid < 0 {
		return nil, fmt.Errorf("negative unpaid parcel count")
	}
	if nUnpaid == 0 {
		if remaining != 0 {
			return nil, fmt.Errorf("no unpaid parcels but %s still unallocated", remaining)
		}
		return []money.Money{}, nil
	}
	return Split(remaining, nUnpaid), nil
}
