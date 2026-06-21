package model

import "github.com/SamuelDenani/fin-buddy/internal/money"

type TxType string

const (
	Income  TxType = "income"
	Expense TxType = "expense"
)

type MethodKind string

const (
	KindCash   MethodKind = "cash"
	KindDebit  MethodKind = "debit"
	KindPix    MethodKind = "pix"
	KindCredit MethodKind = "credit"
)

type Frequency string

const (
	Weekly  Frequency = "weekly"
	Monthly Frequency = "monthly"
	Yearly  Frequency = "yearly"
)

type PaymentMethod struct {
	ID         int64
	Name       string
	Kind       MethodKind
	ClosingDay *int // credit only
	DueDay     *int // credit only
	Active     bool
	CreatedAt  int64
}

type Category struct {
	ID        int64
	Name      string
	Kind      string // expense | income | both
	CreatedAt int64
}

type Tag struct {
	ID   int64
	Name string
}

// Transaction is a single income or expense row. Installment children and
// recurring-generated rows are also transactions, distinguished by their
// optional foreign keys.
type Transaction struct {
	ID             int64
	Type           TxType
	Amount         money.Money // positive; Type gives direction
	CategoryID     int64
	MethodID       *int64
	Title          string
	Note           string
	Date           string // YYYY-MM-DD
	InstallmentID  *int64
	ParcelNo       *int
	PaidAt         *int64
	RecurringID    *int64
	OccurrenceDate *string // set on recurring-generated rows
	CreatedAt      int64

	// Joined display fields (not persisted directly).
	CategoryName string
	MethodName   string
}

type Installment struct {
	ID         int64
	Total      money.Money
	NParcels   int
	CategoryID int64
	MethodID   int64
	Title      string
	Note       string
	StartDate  string // YYYY-MM-DD
	CreatedAt  int64
}

type Recurring struct {
	ID               int64
	Type             TxType
	Amount           money.Money
	CategoryID       int64
	MethodID         *int64
	Title            string
	Note             string
	Frequency        Frequency
	DayOfMonth       *int
	DayOfWeek        *int
	MonthOfYear      *int
	StartDate        string
	EndDate          *string
	Active           bool
	LastMaterialized *string
	CreatedAt        int64
}

type Budget struct {
	ID         int64
	CategoryID int64
	Amount     money.Money
	Month      string // YYYY-MM
}
