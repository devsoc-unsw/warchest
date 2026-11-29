# *Warchest Money Module*
## What is Money Module:
This is an implementation of a logged ledger around Tigerbeetle as the OLTP and Postgres as the OLGP.


# For Developers:
## Use of directories:
### Cmd:
Money module drivers and handlers here 
### Internal:
Private code, for money-module this will just be our config
Folder has special treatment from Go compilers
Money-Module business logic should also exist here
Simple MVC like structure with grpc/service/repository layers here
### Pkg:
Public code, basically library code/generic helps should be placed here
### Cmd:
Only main.go will live here for now
## Endpoints:

All endpoints are exposed over gRPC under the `money_module.MoneyModule` service (defined in `protos/mm.proto`). All `UUID` fields expect 16 raw bytes (`bytes value`).

### Account & Budget Management (Metadata)

| RPC | Request | Response | Description |
| :--- | :--- | :--- | :--- |
| `CreateAccount` | `CreateAccountRequest` (`owner_type`, `owner_id`, `budget_name`) | `WalletDetailsResponse` | Creates a real-ledger account in Postgres and TigerBeetle. |
| `ReadAccount` | `GetWalletDetailsRequest` (`id`) | `WalletDetailsResponse` | Returns metadata (`owner_type`, `owner_id`, `wallet_type`, `wallet_name`, `is_archived`) for a real account. |
| `UpdateAccount` | `UpdateAccountRequest` (`id`, `owner_type`, `owner_id`, `wallet_name`) | `WalletDetailsResponse` | Updates a real account's metadata *(currently unimplemented in service layer)*. |
| `ArchiveAccount` | `ArchiveWalletRequest` (`id`) | `WalletDetailsResponse` | Soft-archives a real account (`archived_at = NOW()`). |
| `CreateBudget` | `CreateBudgetRequest` (`owner_type`, `owner_id`, `budget_name`) | `WalletDetailsResponse` | Creates a virtual-ledger budget in Postgres and TigerBeetle. |
| `ReadBudget` | `GetWalletDetailsRequest` (`id`) | `WalletDetailsResponse` | Returns metadata for a virtual budget. |
| `UpdateBudget` | `UpdateBudgetRequest` (`id`, `owner_type`, `owner_id`, `wallet_name`) | `WalletDetailsResponse` | Updates a virtual budget's metadata *(currently unimplemented in service layer)*. |
| `ArchiveBudget` | `ArchiveWalletRequest` (`id`) | `WalletDetailsResponse` | Soft-archives a virtual budget (`archived_at = NOW()`). |

### Money & Transfer Routes

| RPC | Request | Response | Description |
| :--- | :--- | :--- | :--- |
| `PayAccountFromBudget` | `PaymentRequest` (`payer_id` = budget, `payee_id` = account, `amount`) | `PaymentResponse` (`transaction_id`, `status`) | Moves funds from a virtual budget to a real account using two atomically linked transfers via the virtual & real liquidity pools. |
| `PayBudgetFromAccount` | `PaymentRequest` (`payer_id` = account, `payee_id` = budget, `amount`) | `PaymentResponse` (`transaction_id`, `status`) | Moves funds from a real account to a virtual budget using two atomically linked transfers via the real & virtual liquidity pools. |
| `PayRootFromAccount` | `RootPaymentRequest` (`non_root_id`, `amount`) | `PaymentResponse` (`transaction_id`, `status`) | Moves funds from a real account to the real-ledger world/root account. |
| `PayAccountFromRoot` | `RootPaymentRequest` (`non_root_id`, `amount`) | `PaymentResponse` (`transaction_id`, `status`) | Moves funds from the real-ledger world/root account into a real account. |
| `SendBetweenBudgets` | `SendRequest` (`payer_id`, `payee_id`, `amount`) | `SendResponse` (`transaction_id`, `status`) | Moves funds between two virtual budgets on the virtual ledger. |
| `GetAccountTransfers` | `TransfersRequest` (`id`) | `TransfersResponse` (`repeated Transfer`) | Lists debits and credits from TigerBeetle for a real account. |
| `GetBudgetTransfers` | `TransfersRequest` (`id`) | `TransfersResponse` (`repeated Transfer`) | Lists debits and credits from TigerBeetle for a virtual budget. |
| `GetSocietyTransfers` | `google.protobuf.Empty` | `TransfersResponse` | *Unimplemented* (returns `codes.Unimplemented`). |

### gRPC Status Codes (Transfer & Query Routes)
* **`InvalidArgument`**: Malformed/non-16-byte UUID, zero amount, identical payer & payee, or wrong account type (e.g. passing a budget where a real account is expected).
* **`NotFound`**: Account, budget, payer, or payee does not exist in Postgres.
* **`FailedPrecondition`**: Account/budget is archived or has insufficient funds.
* **`Internal`**: Unexpected Postgres or TigerBeetle transport/execution error.

# To Build:
Run command in the warchest folder:

```docker build -f money-module/Dockerfile -t money-module .```