// This file maps shared HTTP filter DTOs to the ordering contract without accepting a client-selected authorization view.

package ordering

import (
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// queryInput preserves millisecond and array values while pagination remains bounded by the business service.
func queryInput(in v1.OrderFilters, page, size int) service.Query {
	return service.Query{Page: page, PageSize: size, Status: in.Status, Keyword: in.Keyword, ShopID: in.ShopID, CustomerID: in.CustomerID, FactoryID: in.FactoryID, CreatedFrom: in.CreatedFrom, CreatedTo: in.CreatedTo, ProcessCodes: in.ProcessCodes}
}
