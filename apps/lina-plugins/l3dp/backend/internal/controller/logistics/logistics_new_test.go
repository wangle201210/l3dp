// Verify GoFrame binds the optional reprint ticket on both reads and booking.
// This service substitute records the routed IDs and never calls a real carrier.

package logistics

import (
	"context"
	"crypto/rand"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	service "lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// bindingService captures both commercial and ticket scope at the controller boundary.
type bindingService struct {
	service.Service
	previous          int64
	view              ordering.View
	orderID, ticketID int64
}

// GetForTicket observes customer and platform reads.
func (s *bindingService) GetForTicket(_ context.Context, id, ticket int64, view ordering.View) (service.Detail, error) {
	s.orderID, s.ticketID, s.view = id, ticket, view
	return service.Detail{}, nil
}

// Get observes merchant reads that cannot select a ticket.
func (s *bindingService) Get(ctx context.Context, id int64, view ordering.View) (service.Detail, error) {
	return s.GetForTicket(ctx, id, 0, view)
}

// Create observes a platform request including its embedded shipment input.
func (s *bindingService) Create(_ context.Context, id int64, in service.Request) (service.Shipment, error) {
	s.orderID, s.ticketID, s.view = id, in.TicketID, ordering.Platform
	s.previous = in.PreviousShipmentID
	return service.Shipment{}, nil
}

// ReprintException also checks the embedded decision and version binding.
func (s *bindingService) ReprintException(_ context.Context, id int64, in service.ExceptionInput) error {
	if in.Action == service.Rebook && in.Version != nil && *in.Version == 3 && in.Reason == "已核实" {
		s.orderID, s.ticketID, s.view = id, in.TicketID, ordering.Platform
	}
	return nil
}

// TestShipmentRouteBinding guards the default original shipment and rejects invalid ticket IDs before dispatch.
func TestShipmentRouteBinding(t *testing.T) {
	spy := &bindingService{}
	controller, err := NewV1(spy)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("l3dp-logistics-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp/api/v1", func(group *ghttp.RouterGroup) { group.Bind(controller) })
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	req := httptest.NewRequest("POST", "/x/l3dp/api/v1/platform/orders/7/shipment", strings.NewReader(`{"ticketId":91,"previousShipmentId":72,"pickupStart":123}`)).WithContext(t.Context())
	req.Header.Set("Content-Type", "application/json")
	server.ServeHTTP(httptest.NewRecorder(), req)
	if spy.previous != 72 || spy.ticketID != 91 {
		t.Fatal("rebooking guard not bound")
	}
	for _, tc := range []struct {
		method, path, body string
		orderID, ticketID  int64
		view               ordering.View
	}{
		{"PUT", "platform/shipments/8/reprint-exception", `{"ticketId":91,"action":"rebook","version":3,"reason":"已核实"}`, 8, 91, ordering.Platform},
		{"GET", "customer/orders/7/shipment", "", 7, 0, ordering.Customer},
		{"GET", "customer/orders/7/shipment?ticketId=91", "", 7, 91, ordering.Customer},
		{"GET", "platform/orders/7/shipment?ticketId=91", "", 7, 91, ordering.Platform},
		{"GET", "shop/orders/7/shipment?ticketId=91", "", 7, 0, ordering.Merchant},
		{"POST", "platform/orders/7/shipment", `{"ticketId":91,"pickupStart":123}`, 7, 91, ordering.Platform},
		{"POST", "platform/orders/7/shipment", `{"ticketId":-1,"pickupStart":123}`, 0, 0, ""},
	} {
		*spy = bindingService{}
		req := httptest.NewRequest(tc.method, "/x/l3dp/api/v1/"+tc.path, strings.NewReader(tc.body)).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		server.ServeHTTP(httptest.NewRecorder(), req)
		if spy.orderID != tc.orderID || spy.ticketID != tc.ticketID || spy.view != tc.view {
			t.Fatalf("%s %s: got order=%d ticket=%d view=%s", tc.method, tc.path, spy.orderID, spy.ticketID, spy.view)
		}
	}
}
