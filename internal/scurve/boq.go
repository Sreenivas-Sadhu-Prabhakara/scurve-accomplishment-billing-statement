package scurve

import (
	"fmt"
	"strings"
)

// BOQItem is one line of the bill of quantities: what the contract calls it,
// the contract quantity and the unit price. Its amount — quantity times price —
// is derived, never stored, so it cannot drift out of step with the two figures
// it comes from.
type BOQItem struct {
	ID          int        `json:"id"`
	ItemNo      string     `json:"itemNo"`
	Description string     `json:"description"`
	Unit        string     `json:"unit"`
	ContractQty Milliunits `json:"contractQty"`
	UnitPrice   Centavos   `json:"unitPrice"`
}

// Amount is the contract amount of the line: contract quantity times unit
// price, to the whole centavo.
func (it BOQItem) Amount() Centavos { return ValueOf(it.ContractQty, it.UnitPrice) }

// ContractAmount is the sum of the line amounts: the whole contract value as the
// bill of quantities carries it.
func ContractAmount(items []BOQItem) Centavos {
	var total Centavos
	for _, it := range items {
		total += it.Amount()
	}
	return total
}

// WeightBips is a line's cost weight as basis points of the contract amount,
// for display only. The tool never works accomplishment out by summing these
// rounded weights — rounded weights do not sum to exactly 100% — it works it out
// from the peso value of work done against the peso contract amount. The weight
// is shown so an operator can see which items carry the billing, not so the
// arithmetic can lean on it.
func WeightBips(amount, contract Centavos) int {
	return RatioBips(amount, contract)
}

func validateItem(it BOQItem) (BOQItem, error) {
	it.ItemNo = strings.TrimSpace(it.ItemNo)
	it.Description = strings.TrimSpace(it.Description)
	it.Unit = strings.TrimSpace(it.Unit)
	if it.ItemNo == "" {
		return it, fmt.Errorf("every item needs an item number as the contract writes it")
	}
	if len(it.ItemNo) > MaxItemNoLen {
		return it, fmt.Errorf("the item number %q is too long", it.ItemNo)
	}
	if it.Description == "" {
		return it, fmt.Errorf("item %s needs a description", it.ItemNo)
	}
	if len(it.Description) > MaxTextLen {
		return it, fmt.Errorf("the description of item %s is too long", it.ItemNo)
	}
	if it.Unit == "" {
		return it, fmt.Errorf("item %s needs a unit (cu.m, kg, l.m, lot)", it.ItemNo)
	}
	if len(it.Unit) > MaxUnitLen {
		return it, fmt.Errorf("the unit of item %s is too long", it.ItemNo)
	}
	if it.ContractQty <= 0 {
		return it, fmt.Errorf("item %s needs a contract quantity greater than nought", it.ItemNo)
	}
	if it.UnitPrice < 0 {
		return it, fmt.Errorf("item %s cannot have a negative unit price", it.ItemNo)
	}
	return it, nil
}

// LookAlikes returns the item numbers already on the register that fold to the
// same key as the given one (case, spaces and punctuation ignored) but are not
// written identically — "B.3(1)" beside "b3 1". They are returned so the
// interface can show them next to the item being added, because one item number
// typed two ways becomes two lines that each bill a part of the same work.
func (r *Register) LookAlikes(itemNo string, exceptID int) []string {
	key := normKey(itemNo)
	if key == "" {
		return nil
	}
	var out []string
	for _, it := range r.Items {
		if it.ID == exceptID {
			continue
		}
		if normKey(it.ItemNo) == key && it.ItemNo != strings.TrimSpace(itemNo) {
			out = append(out, it.ItemNo)
		}
	}
	return out
}

// PutItem adds a bill-of-quantities line, or updates one in place when id names
// an existing line. An exact-duplicate item number on a different line is
// refused; a look-alike is allowed but reported by LookAlikes so the operator
// is warned rather than silently given two lines.
func (r *Register) PutItem(in BOQItem) (BOQItem, error) {
	item, err := validateItem(in)
	if err != nil {
		return BOQItem{}, err
	}
	// Refuse an exact-duplicate item number on another line.
	for _, it := range r.Items {
		if it.ID != item.ID && it.ItemNo == item.ItemNo {
			return BOQItem{}, fmt.Errorf("item number %s is already on the bill of quantities", item.ItemNo)
		}
	}
	if item.ID != 0 {
		for i := range r.Items {
			if r.Items[i].ID == item.ID {
				r.Items[i] = item
				return item, nil
			}
		}
		return BOQItem{}, fmt.Errorf("no bill-of-quantities line has id %d", item.ID)
	}
	if len(r.Items) >= MaxItems {
		return BOQItem{}, fmt.Errorf("this tool holds at most %d bill-of-quantities lines", MaxItems)
	}
	item.ID = r.NextItemID
	r.NextItemID++
	r.Items = append(r.Items, item)
	return item, nil
}

// RemoveItem drops a line from the bill of quantities. It does not touch any
// recorded billing: a billing keeps its own snapshot of every line it billed,
// so removing a line here never changes a figure already claimed. BillingsUsing
// reports which recorded billings still carry the line, so the operator is told
// before the line disappears from the live bill.
func (r *Register) RemoveItem(id int) error {
	for i := range r.Items {
		if r.Items[i].ID == id {
			r.Items = append(r.Items[:i], r.Items[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no bill-of-quantities line has id %d", id)
}

// FindItem returns a copy of the line with the given id.
func (r *Register) FindItem(id int) (BOQItem, bool) {
	for _, it := range r.Items {
		if it.ID == id {
			return it, true
		}
	}
	return BOQItem{}, false
}

// BillingsUsing counts the recorded billings whose snapshot includes the line
// with the given id. It backs the warning shown before a line is edited or
// removed (the figures in those billings are frozen and will not change).
func (r *Register) BillingsUsing(itemID int) int {
	n := 0
	for _, b := range r.ActiveBillings() {
		for _, ln := range b.Lines {
			if ln.ItemID == itemID {
				n++
				break
			}
		}
	}
	return n
}
