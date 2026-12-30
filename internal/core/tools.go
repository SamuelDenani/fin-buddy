package core

var ownerAndChat = []Actor{Owner, Chat}

// Tools is every action there is. One without an Audience is the owner's alone.
func Tools() []Tool {
	return []Tool{
		define(Tool{Name: "add_entry", Description: "Record an expense or an income, in one go or in parcels on a credit card.", Audience: ownerAndChat}, addEntry),
		define(Tool{Name: "edit_entry", Description: "Change fields of one entry. Parcels change through edit_installment."}, editEntry),
		define(Tool{Name: "delete_entry", Description: "Delete one entry. Parcels go with delete_installment. From the chat, only entries the chat recorded.", Destructive: true, Audience: ownerAndChat}, deleteEntry),
		define(Tool{Name: "list_entries", Description: "List entries, newest first, filtered by period, type, category or payment method.", ReadOnly: true}, listEntries),

		define(Tool{Name: "list_installments", Description: "List purchases in parcels and how many parcels are paid.", ReadOnly: true}, listInstallments),
		define(Tool{Name: "list_parcels", Description: "List the parcels of one purchase.", ReadOnly: true}, listParcels),
		define(Tool{Name: "pay_parcel", Description: "Mark the next unpaid parcel of a purchase as paid."}, payParcel),
		define(Tool{Name: "edit_installment", Description: "Change the total or the number of parcels, redistributing only the unpaid ones."}, editInstallment),
		define(Tool{Name: "delete_installment", Description: "Delete a purchase and all of its parcels. From the chat, only purchases the chat recorded.", Destructive: true, Audience: ownerAndChat}, deleteInstallment),

		define(Tool{Name: "add_rule", Description: "Create a weekly, monthly or yearly rule and record what it already owes."}, addRule),
		define(Tool{Name: "list_rules", Description: "List recurring rules.", ReadOnly: true}, listRules),
		define(Tool{Name: "set_rule_active", Description: "Pause or resume a recurring rule."}, setRuleActive),
		define(Tool{Name: "delete_rule", Description: "Delete a recurring rule and keep the entries it made.", Destructive: true}, deleteRule),
		define(Tool{Name: "run_rules", Description: "Record every occurrence due by today. Running it twice adds nothing.", Audience: []Actor{Owner, System}}, runRules),
		define(Tool{Name: "count_due", Description: "Count the occurrences run_rules would record.", ReadOnly: true}, countDue),

		define(Tool{Name: "list_categories", Description: "List categories, optionally only those that take one type of entry.", ReadOnly: true, Audience: ownerAndChat}, listCategories),
		define(Tool{Name: "add_category", Description: "Create a category."}, addCategory),
		define(Tool{Name: "delete_category", Description: "Delete a category nothing uses.", Destructive: true}, deleteCategory),

		define(Tool{Name: "list_methods", Description: "List payment methods.", ReadOnly: true, Audience: ownerAndChat}, listMethods),
		define(Tool{Name: "add_method", Description: "Create a payment method."}, addMethod),
		define(Tool{Name: "edit_method", Description: "Rename a payment method or change its kind, card days or active flag."}, editMethod),
		define(Tool{Name: "delete_method", Description: "Delete a payment method nothing uses.", Destructive: true}, deleteMethod),

		define(Tool{Name: "set_budget", Description: "Set what a category may spend in a month."}, setBudget),
		define(Tool{Name: "list_budgets", Description: "List budgets.", ReadOnly: true}, listBudgets),
		define(Tool{Name: "budget_status", Description: "Compare each budget of a month to what was spent.", ReadOnly: true}, budgetStatus),

		define(Tool{Name: "diagnose", Description: "Income, expense and expense per category for a month or a range.", ReadOnly: true}, diagnose),
		define(Tool{Name: "open_invoices", Description: "Preview the open credit-card invoices.", ReadOnly: true}, openInvoices),
		define(Tool{Name: "month_summary", Description: "Income, expenses and budget left for a month, in totals only.", ReadOnly: true, Audience: ownerAndChat}, monthSummary),
		define(Tool{Name: "month_data", Description: "Everything the monthly analysis reads.", ReadOnly: true}, monthData),

		define(Tool{Name: "get_config", Description: "Read every setting.", ReadOnly: true}, getConfig),
		define(Tool{Name: "set_config", Description: "Change one setting."}, setConfig),
	}
}
