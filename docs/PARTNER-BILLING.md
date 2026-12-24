# Partner billing and reseller accounting

## Operating model

Each partner has an independent customer list, a dedicated price list, a prepaid credit balance, an accrued commission balance, sales history, and a timestamped account ledger. Partner IDs are derived from the authenticated session; partner API requests cannot select another partner's account.

All amounts are stored as PostgreSQL NUMERIC values with two decimal places. The application does not assume a currency symbol: the operator must communicate the configured monetary unit to partners.

## Price list

An administrator opens مدیریت همکاران → امور مالی and configures one or more service rows for a partner:

- Service key: stable identifier used by sales records.
- Service name: label displayed to the partner.
- Sale price: customer-facing unit price.
- Partner cost: unit cost charged to the partner wallet. It cannot exceed the sale price.
- Commission rate: percentage of the margin (sale price minus partner cost) credited to the partner commission balance.
- Enabled: disabled services cannot be sold.

Replacing a price list does not rewrite existing sales; each sale stores a snapshot of the prices and commission rate used at that time.

## Customer and sale workflow

1. A partner creates a customer record in their own workspace.
2. The partner chooses that customer, an enabled service, and a quantity.
3. Darkoob calculates totals on the server from the assigned price list. The browser never supplies trusted prices or commission amounts.
4. In one database transaction, Darkoob locks the partner profile, verifies the prepaid balance, debits the partner cost, credits the commission balance, writes a sale snapshot, and adds a ledger entry.
5. If the wallet does not have enough credit, the transaction is rejected without creating a sale.

Customer records with sales history cannot be deleted. Partners can filter their sales by customer. Administrators can view partner-wide sales summaries and per-customer reports.

## Wallet and ledger

Administrators can add or subtract credit with a required description. A debit that would make the balance negative is rejected. Initial credit and subsequent edits through the partner profile editor are also written to the ledger. Partner ledger entries include wallet and commission deltas plus the resulting balances.

Administrators can record commission payouts after making an external transfer; the operation debits the commission balance and adds a ledger entry. Darkoob does not initiate or verify the bank transfer itself. Recurring customer subscriptions, automated payment collection, invoices and tax documents are not yet implemented. Sales are recorded as paid transactions by the partner; payment settlement outside Darkoob is not independently verified.
