# Finance

The **Finance** section shows how much your infrastructure costs and how much traffic it
uses, so that you know your own costs and can set a price if you resell access.

![Finance: expenses, traffic utilization and the sale price calculator](../assets/screenshots/finance.png)

## What it shows

- **Expenses** for a period (7 / 30 / 90 days or a calendar month): the prices of the servers are added up
  by segments of their history, with a daily trend. Currencies are not mixed: they are converted to the one you choose at
  the rates of the Bank of Russia. If the panel has no Bank of Russia rate dated within the last 7 days, amounts in other
  currencies are left out of the total, and the panel warns you about it.
- **Traffic utilization**: how much has been used against the quotas of your plans, on all servers.
- **Cost per gigabyte**, based on the traffic actually used.
- **Sale price calculator**: an estimate of the price per GB or per device per month with the markup you choose,
  and a forecast of revenue and profit at the current usage.

You set the price of a server on its [page](servers.md) in the "Cost" block (amount, currency, period,
payment day). The panel keeps the price history in segments, so expenses are counted correctly even after
you change the plan.
