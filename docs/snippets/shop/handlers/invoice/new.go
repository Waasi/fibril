package invoice

import "shop/types"

func New(deps types.Deps) InvoiceHandler {
	return InvoiceHandler{
		ListInvoices:  listInvoices(deps),
		GetInvoice:    getInvoice(deps),
		NewInvoice:    newInvoice(deps),
		CreateInvoice: createInvoice(deps),
		EditInvoice:   editInvoice(deps),
		UpdateInvoice: updateInvoice(deps),
		DeleteInvoice: deleteInvoice(deps),
	}
}
