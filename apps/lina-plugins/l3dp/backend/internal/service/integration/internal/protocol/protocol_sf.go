// This file implements SF's standard-service form signature and official create, query, route and cancellation messages.
// SF route pushes stay disabled until the account's authenticated callback contract is supplied.
// Primary schemas: https://qiao.sf-express.com/doc/download/丰桥平台新API接口规范.pdf
// Current authentication: https://open.sf-express.com/developSupport/976720?authId=1

package protocol

import (
	"cmp"
	"context"
	"crypto/md5" // SF's published standard-service protocol mandates MD5; this is not a password hash.
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"lina-plugin-l3dp/backend/internal/domain"
)

// sfService is an official provider service code, never a plugin business status.
type sfService string

// sfErrorCode names only the official failures whose order absence is explicit.
type sfErrorCode string

// sfRouteCode retains the official operation codes separately from normalized business event types.
type sfRouteCode string

const (
	sfCreate            sfService   = "EXP_RECE_CREATE_ORDER"
	sfSearch            sfService   = "EXP_RECE_SEARCH_ORDER_RESP"
	sfRoutes            sfService   = "EXP_RECE_SEARCH_ROUTES"
	sfCancel            sfService   = "EXP_RECE_UPDATE_ORDER"
	sfOrderMissing      sfErrorCode = "6150"
	sfOrderNotPlaced    sfErrorCode = "8024"
	sfCancellationCheck sfErrorCode = "8037"
	sfRoutePickedUp     sfRouteCode = "50"
	sfRouteReceived     sfRouteCode = "54"
	sfRouteDelivered    sfRouteCode = "80"
)

// errSFOrderNotAccepted is internal evidence from the order-query service, never a transport or creation failure.
var errSFOrderNotAccepted = gerror.New("SF order query confirms that the original order is absent")

// errSFCancellationCheck is not proof of cancellation. Only a matching update response can release a waybill.
var errSFCancellationCheck = gerror.New("SF requires cancellation verification under the original order number")

// sfOrder is shared by the official create/query/cancel responses; numeric metadata is allowed as number or string.
type sfOrder struct {
	Number       string          `json:"orderId"`
	FilterResult json.RawMessage `json:"filterResult"`
	ResultStatus json.RawMessage `json:"resStatus"`
	Waybills     []struct {
		Type   json.RawMessage `json:"waybillType"`
		Number string          `json:"waybillNo"`
	} `json:"waybillNoInfoList"`
}

// sfContact is the domestic, platform-owned address projection accepted by SF contactInfoList.
type sfContact struct {
	Type     int    `json:"contactType"`
	Contact  string `json:"contact"`
	Mobile   string `json:"mobile"`
	Country  string `json:"country"`
	Province string `json:"province"`
	City     string `json:"city"`
	County   string `json:"county"`
	Address  string `json:"address"`
}

// sfPackage retains exact decimal kilograms; no synthetic parcel weight is assumed.
type sfPackage struct {
	WeightKg  string `json:"weightKg"`
	ParcelQty int    `json:"parcelQty"`
	CargoName string `json:"cargoName"`
}

// sfDigest uses the account's simple-MD5 authentication mode on original UTF-8 bytes.
// Standard-MD5's pre-encoding produces A1006 for this account; form encoding still happens once below.
func sfDigest(data, timestamp, checkword string) string {
	digest := md5.Sum([]byte(data + timestamp + checkword))
	return base64.StdEncoding.EncodeToString(digest[:])
}

// sfRequest signs the exact UTF-8 msgData bytes once; its caller owns retry and idempotent merchant numbers.
func (s *Client) sfRequest(ctx context.Context, code sfService, input any) (json.RawMessage, error) {
	c := s.config.SF
	if c.PartnerID == "" || c.Checkword == "" {
		return nil, domain.Unavailable(nil)
	}
	data, err := json.Marshal(input)
	if err != nil {
		return nil, domain.Invalid()
	}
	requestID, err := nonce()
	if err != nil {
		return nil, err
	}
	timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	form := url.Values{"partnerID": {c.PartnerID}, "requestID": {requestID}, "serviceCode": {string(code)}, "timestamp": {timestamp}, "msgData": {string(data)}, "msgDigest": {sfDigest(string(data), timestamp, c.Checkword)}}
	headers := make(http.Header)
	headers.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	headers.Set("Accept", "application/json")
	body, _, status, err := s.remote(ctx, http.MethodPost, c.BaseURL, strings.NewReader(form.Encode()), headers)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, domain.Unavailable(gerror.New("SF rejected the HTTP request"))
	}
	var reply struct {
		Code string          `json:"apiResultCode"`
		Data json.RawMessage `json:"apiResultData"`
	}
	if err = json.Unmarshal(body, &reply); err != nil || reply.Code != "A1000" || len(reply.Data) == 0 {
		return nil, domain.Unavailable(gerror.New("SF rejected the standard-service request"))
	}
	if reply.Data[0] == '"' {
		var value string
		if err = json.Unmarshal(reply.Data, &value); err != nil {
			return nil, domain.Unavailable(nil)
		}
		reply.Data = []byte(value)
	}
	return sfBusinessData(reply.Data, code)
}

// sfBusinessData checks both protocol layers; the documented cancellation response has direct resStatus instead of a success wrapper.
func sfBusinessData(data json.RawMessage, code sfService) (json.RawMessage, error) {
	var business struct {
		Success   *bool           `json:"success"`
		ErrorCode json.RawMessage `json:"errorCode"`
		Data      json.RawMessage `json:"msgData"`
	}
	if err := json.Unmarshal(data, &business); err != nil {
		return nil, domain.Unavailable(gerror.New("invalid SF business response"))
	}
	errorCode := sfScalar(business.ErrorCode)
	if business.Success == nil {
		if code == sfCancel && (errorCode == "" || errorCode == "S0000" || errorCode == "0") {
			return data, nil
		}
		return nil, domain.Unavailable(nil)
	}
	if code == sfSearch && !*business.Success && sfErrorCode(errorCode) == sfCancellationCheck &&
		(len(business.Data) == 0 || string(business.Data) == "null") {
		return nil, domain.Unavailable(errSFCancellationCheck)
	}
	// This classification is deliberately query-specific. The same code from create/cancel/route APIs cannot authorize dispatch.
	if code == sfSearch && !*business.Success && (sfErrorCode(errorCode) == sfOrderMissing || sfErrorCode(errorCode) == sfOrderNotPlaced) {
		return nil, domain.Unavailable(errSFOrderNotAccepted)
	}
	if !*business.Success || (errorCode != "" && errorCode != "S0000" && errorCode != "0") || len(business.Data) == 0 || string(business.Data) == "null" {
		return nil, domain.Unavailable(gerror.New("SF rejected the business operation"))
	}
	return business.Data, nil
}

// sfScalar accepts official metadata occasionally rendered as JSON numbers instead of strings.
func sfScalar(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	if raw[0] != '"' {
		return string(raw)
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return value
}

// sfAddress maps the actual catalog address snapshots without allowing a caller-provided contact type or country.
func sfAddress(data json.RawMessage, contactType int) (sfContact, error) {
	var in struct {
		Name          string `json:"name"`
		Phone         string `json:"phone"`
		ContactName   string `json:"contactName"`
		ContactPhone  string `json:"contactPhone"`
		ReceiverName  string `json:"receiverName"`
		ReceiverPhone string `json:"receiverPhone"`
		Province      string `json:"province"`
		City          string `json:"city"`
		District      string `json:"district"`
		Address       string `json:"address"`
	}
	if json.Unmarshal(data, &in) != nil {
		return sfContact{}, domain.Invalid()
	}
	out := sfContact{Type: contactType, Contact: cmp.Or(in.Name, in.ContactName, in.ReceiverName), Mobile: cmp.Or(in.Phone, in.ContactPhone, in.ReceiverPhone), Country: "CN", Province: in.Province, City: in.City, County: in.District, Address: in.Address}
	if !domain.ValidSFAddress(out.Contact, out.Mobile, out.Province, out.City, out.County, out.Address) {
		return sfContact{}, domain.Invalid()
	}
	return out, nil
}

// ValidateSFParcel checks the immutable declaration before an order can be reserved for dispatch.
func ValidateSFParcel(data json.RawMessage) error {
	_, err := sfParcel(data)
	return err
}

// SameSFParcel compares carrier fields after decoding, independent of JSONB key order and decimal padding.
func SameSFParcel(frozen, submitted json.RawMessage) bool {
	original, err := sfParcel(frozen)
	if err != nil {
		return false
	}
	current, err := sfParcel(submitted)
	if err != nil || original.ParcelQty != current.ParcelQty || original.CargoName != current.CargoName {
		return false
	}
	weight, err := domain.PositiveDecimal(original.WeightKg)
	if err != nil {
		return false
	}
	other, err := domain.PositiveDecimal(current.WeightKg)
	return err == nil && weight.Cmp(other) == 0
}

// sfParcel validates the actual declared gross weight to the official three-decimal kilogram precision.
func sfParcel(data json.RawMessage) (sfPackage, error) {
	var parcel sfPackage
	if json.Unmarshal(data, &parcel) != nil {
		return sfPackage{}, domain.Invalid()
	}
	if _, err := domain.PositiveDecimal(parcel.WeightKg); err != nil {
		return sfPackage{}, err
	}
	_, decimals, _ := strings.Cut(parcel.WeightKg, ".")
	// Weight is serialized as json.Number. Leading zeroes and incomplete decimals would fail after reservation.
	if !json.Valid([]byte(parcel.WeightKg)) || len(decimals) > 3 || parcel.ParcelQty != 1 || strings.TrimSpace(parcel.CargoName) == "" || len(parcel.CargoName) > 128 {
		// The current local shipment model persists one actual waybill, so multi-parcel orders must not lose child waybills.
		return sfPackage{}, domain.Invalid()
	}
	return parcel, nil
}

// CreateShipment requests actual courier pickup and preserves the optional appointed end through SF's documented extension.
func (s *Client) CreateShipment(ctx context.Context, in ShipmentRequest) (ShipmentResult, error) {
	if !cleanNumber(in.Number, 64) || in.PickupStart.IsZero() || (!in.PickupEnd.IsZero() && !in.PickupEnd.After(in.PickupStart)) {
		return ShipmentResult{}, domain.Invalid()
	}
	product, err := strconv.Atoi(in.Product)
	if err != nil || product <= 0 || product > 99999 {
		return ShipmentResult{}, domain.Invalid()
	}
	sender, err := sfAddress(in.Sender, 1)
	if err != nil {
		return ShipmentResult{}, err
	}
	receiver, err := sfAddress(in.Receiver, 2)
	if err != nil {
		return ShipmentResult{}, err
	}
	parcel, err := sfParcel(in.Package)
	if err != nil {
		return ShipmentResult{}, err
	}
	c := s.config.SF
	if c.PayMethod < 1 || c.PayMethod > 3 || (c.PayMethod == 3 && c.MonthlyCard == "") || (c.PayMethod == 2 && c.MonthlyCard != "") {
		return ShipmentResult{}, domain.Unavailable(nil)
	}
	request := struct {
		Language    string      `json:"language"`
		Number      string      `json:"orderId"`
		Contacts    []sfContact `json:"contactInfoList"`
		MonthlyCard string      `json:"monthlyCard,omitempty"`
		PayMethod   int         `json:"payMethod"`
		Product     int         `json:"expressTypeId"`
		ParcelQty   int         `json:"parcelQty"`
		Weight      json.Number `json:"totalWeight"`
		Pickup      string      `json:"sendStartTm"`
		CallCourier int         `json:"isDocall"`
		Extra       []struct {
			Name  string `json:"attrName"`
			Value string `json:"attrVal"`
		} `json:"extraInfoList,omitempty"`
		Cargo []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"cargoDetails"`
	}{Language: "zh-CN", Number: in.Number, Contacts: []sfContact{sender, receiver}, MonthlyCard: c.MonthlyCard, PayMethod: c.PayMethod, Product: product, ParcelQty: parcel.ParcelQty, Weight: json.Number(parcel.WeightKg), Pickup: in.PickupStart.In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02 15:04:05"), CallCourier: 1}
	if !in.PickupEnd.IsZero() {
		request.Extra = append(request.Extra, struct {
			Name  string `json:"attrName"`
			Value string `json:"attrVal"`
		}{"pickupAppointEndTime", in.PickupEnd.In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02 15:04:05")})
	}
	request.Cargo = append(request.Cargo, struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}{parcel.CargoName, 1})
	data, err := s.sfRequest(ctx, sfCreate, request)
	if err != nil {
		return ShipmentResult{}, err
	}
	return sfShipment(data, in.Number)
}

// sfShipment keeps manual screening pending and returns only provider-assigned mother-waybill numbers.
func sfShipment(data []byte, expectedNumber string) (ShipmentResult, error) {
	var order sfOrder
	if json.Unmarshal(data, &order) != nil || order.Number != expectedNumber {
		return ShipmentResult{}, domain.Conflict()
	}
	out := ShipmentResult{Number: order.Number, CarrierOrderNo: order.Number, State: string(domain.Waiting)}
	out.Unserviceable = sfScalar(order.FilterResult) == "3"
	hasNumber := false
	for _, waybill := range order.Waybills {
		if waybill.Number == "" {
			continue
		}
		hasNumber = true
		if sfScalar(waybill.Type) == "1" {
			out.TrackingNo = waybill.Number
			break
		}
	}
	if out.Unserviceable {
		// A contradictory number blocks rebooking even when it is not a usable tracking identity.
		out.UnverifiedWaybill = hasNumber && out.TrackingNo == ""
		return out, nil
	}
	if out.TrackingNo != "" {
		out.State = string(domain.Ordered)
		return out, nil
	}
	if sfScalar(order.FilterResult) != "1" {
		return ShipmentResult{}, domain.Unavailable(gerror.New("SF has not assigned an actual waybill"))
	}
	return out, nil
}

// QueryShipment makes exactly two bounded provider queries: order result then actual routes for its returned waybill.
func (s *Client) QueryShipment(ctx context.Context, number string) (ShipmentResult, error) {
	if !cleanNumber(number, 64) {
		return ShipmentResult{}, domain.Invalid()
	}
	request := struct {
		Number   string `json:"orderId"`
		Language string `json:"language"`
	}{number, "zh-CN"}
	data, err := s.sfRequest(ctx, sfSearch, request)
	if errors.Is(err, errSFCancellationCheck) {
		return ShipmentResult{Number: number, CancellationCheck: true}, err
	}
	if errors.Is(err, errSFOrderNotAccepted) {
		return ShipmentResult{Number: number, CarrierOrderNo: number, State: string(domain.Failed)}, nil
	}
	if err != nil {
		return ShipmentResult{}, err
	}
	out, err := sfShipment(data, number)
	if err != nil || out.Unserviceable || out.TrackingNo == "" {
		return out, err
	}
	routes := struct {
		Language int      `json:"language"`
		Type     int      `json:"trackingType"`
		Numbers  []string `json:"trackingNumber"`
		Method   int      `json:"methodType"`
	}{0, 2, []string{number}, 1}
	data, err = s.sfRequest(ctx, sfRoutes, routes)
	if err != nil {
		return out, err
	}
	routed, err := sfRouteResult(out, data)
	if err != nil {
		// The order lookup independently verified this waybill. Never return partially parsed routes.
		return out, err
	}
	return routed, nil
}

// sfRouteResult correlates the actual waybill and derives terminal facts from SF's published route operation codes.
func sfRouteResult(out ShipmentResult, data []byte) (ShipmentResult, error) {
	var reply struct {
		Results []struct {
			Waybill string `json:"mailNo"`
			Number  string `json:"orderId"`
			Routes  []struct {
				Time    string `json:"acceptTime"`
				Address string `json:"acceptAddress"`
				Code    string `json:"opcode"`
				Remark  string `json:"remark"`
			} `json:"routes"`
		} `json:"routeResps"`
	}
	if json.Unmarshal(data, &reply) != nil {
		return ShipmentResult{}, domain.Unavailable(nil)
	}
	for _, result := range reply.Results {
		// Order-number queries can return orderId with a null mailNo (including the official sandbox).
		// Require at least one exact identity and reject any contradictory identity supplied alongside it.
		if (result.Waybill == "" && result.Number == "") ||
			(result.Waybill != "" && result.Waybill != out.TrackingNo) ||
			(result.Number != "" && result.Number != out.Number) {
			return ShipmentResult{}, domain.Conflict()
		}
		for _, route := range result.Routes {
			at, err := time.ParseInLocation("2006-01-02 15:04:05", route.Time, time.FixedZone("Asia/Shanghai", 8*60*60))
			if err != nil || route.Code == "" {
				return ShipmentResult{}, domain.Conflict()
			}
			digest := sha256.Sum256([]byte(out.TrackingNo + "\n" + route.Code + "\n" + route.Time + "\n" + route.Address + "\n" + route.Remark))
			typeValue := sfRouteType(sfRouteCode(route.Code))
			out.Events = append(out.Events, ShipmentEvent{Key: hex.EncodeToString(digest[:]), Type: string(typeValue), Code: route.Code, At: at, Address: route.Address, Description: route.Remark})
			if typeValue == domain.PickedUp && (out.PickedUpAt.IsZero() || at.Before(out.PickedUpAt)) {
				out.PickedUpAt = at
			}
			if typeValue == domain.Delivered && (out.DeliveredAt.IsZero() || at.Before(out.DeliveredAt)) {
				out.DeliveredAt = at
			}
		}
	}
	slices.SortFunc(out.Events, func(a, b ShipmentEvent) int { return a.At.Compare(b.At) })
	if !out.DeliveredAt.IsZero() {
		out.State = string(domain.Delivered)
	} else if !out.PickedUpAt.IsZero() {
		out.State = string(domain.PickedUp)
	}
	return out, nil
}

// sfRouteType classifies only codes confirmed by the standard route contract; unknown codes retain their original value.
func sfRouteType(code sfRouteCode) domain.Status {
	switch code {
	case sfRoutePickedUp, sfRouteReceived:
		return domain.PickedUp
	case sfRouteDelivered:
		return domain.Delivered
	default:
		return domain.Unknown
	}
}

// CancelShipment requires SF's explicit cancellation status 2; a transport success alone cannot mark the shipment cancelled.
func (s *Client) CancelShipment(ctx context.Context, number string) (ShipmentResult, error) {
	if !cleanNumber(number, 64) {
		return ShipmentResult{}, domain.Invalid()
	}
	request := struct {
		Number string `json:"orderId"`
		Action int    `json:"dealType"`
	}{number, 2}
	data, err := s.sfRequest(ctx, sfCancel, request)
	if err != nil {
		return ShipmentResult{}, err
	}
	var reply sfOrder
	if json.Unmarshal(data, &reply) != nil || reply.Number != number || sfScalar(reply.ResultStatus) != "2" {
		return ShipmentResult{}, domain.Conflict()
	}
	return ShipmentResult{Number: number, CarrierOrderNo: number, State: string(domain.Cancelled)}, nil
}

// VerifyShipment never treats an unsigned public RoutePushService payload as proof; authenticated standard queries remain available.
func (s *Client) VerifyShipment(context.Context, http.Header, []byte) (ShipmentResult, error) {
	return ShipmentResult{}, domain.Unavailable(gerror.New("SF account-specific callback authentication is not configured"))
}
