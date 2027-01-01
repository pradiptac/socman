package property

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	building := endpoint.Record{Param: "buildingId", What: "building"}
	floor := endpoint.Record{Param: "floorId", What: "floor"}
	unit := endpoint.Record{Param: "unitId", What: "unit"}
	ownership := endpoint.Record{Param: "ownershipId", What: "ownership"}
	occupancy := endpoint.Record{Param: "occupancyId", What: "occupancy"}
	member := endpoint.Record{Param: "householdMemberId", What: "household member"}
	request := endpoint.Record{Param: "moveRequestId", What: "request"}
	agreement := endpoint.Record{Param: "agreementId", What: "agreement"}
	place := endpoint.Record{Param: "parkingPlaceId", What: "parking place"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, manage, verify := authorization.UnitView, authorization.UnitManage, authorization.OwnershipVerify
	return []httpx.Route{
		route("GET", "/societies/{societyId}/buildings", view, endpoint.Get(society, s.Buildings)),
		route("POST", "/societies/{societyId}/buildings", manage, endpoint.Create(society, s.CreateBuilding)),
		route("PATCH", "/buildings/{buildingId}", manage, endpoint.Act(building, s.UpdateBuilding)),
		route("GET", "/buildings/{buildingId}/floors", view, endpoint.Get(building, s.Floors)),
		route("PATCH", "/floors/{floorId}", manage, endpoint.Act(floor, s.UpdateFloor)),
		route("GET", "/societies/{societyId}/units", view, s.getUnits),
		route("POST", "/buildings/{buildingId}/units", manage, endpoint.Change(building, s.AddUnits)),
		route("GET", "/units/{unitId}", view, endpoint.Get(unit, s.Unit)),
		route("PATCH", "/units/{unitId}", manage, endpoint.Act(unit, s.UpdateUnit)),
		route("GET", "/units/{unitId}/ownerships", view, endpoint.Get(unit, s.Ownerships)),
		route("POST", "/units/{unitId}/ownerships", manage, endpoint.Create(unit, s.AddOwnership)),
		route("POST", "/units/{unitId}/transfer", manage, endpoint.Change(unit, s.TransferUnit)),
		route("POST", "/ownerships/{ownershipId}/end", manage, endpoint.Act(ownership, s.EndOwnership)),
		route("POST", "/ownerships/{ownershipId}/verify", verify, endpoint.Do(ownership, s.VerifyOwnership)),
		route("POST", "/ownerships/{ownershipId}/reject", verify, endpoint.Act(ownership, s.RejectOwnership)),
		route("PUT", "/ownerships/{ownershipId}/proof", manage, s.putProof),
		route("GET", "/ownerships/{ownershipId}/proof", verify, endpoint.Get(ownership, s.Proof)),
		route("GET", "/units/{unitId}/occupancies", view, endpoint.Get(unit, s.Occupancies)),
		route("POST", "/units/{unitId}/occupancies", manage, endpoint.Create(unit, s.MoveIn)),
		route("POST", "/occupancies/{occupancyId}/end", manage, endpoint.Act(occupancy, s.MoveOut)),
		route("POST", "/occupancies/{occupancyId}/members", manage, endpoint.Create(occupancy, s.AddHouseholdMember)),
		route("POST", "/household-members/{householdMemberId}/end", manage, endpoint.Act(member, s.EndHouseholdMember)),
		route("GET", "/units/{unitId}/leaving", manage, endpoint.Get(unit, s.Leaving)),
		route("GET", "/societies/{societyId}/rental-agreements", authorization.AgreementView, endpoint.Get(society, s.RentedHomes)),
		route("GET", "/units/{unitId}/rental-agreements", authorization.AgreementView, endpoint.Get(unit, s.Agreements)),
		route("POST", "/units/{unitId}/rental-agreements", authorization.AgreementManage, endpoint.Create(unit, s.AddAgreement)),
		route("POST", "/rental-agreements/{agreementId}/remove", authorization.AgreementManage, endpoint.Act(agreement, s.RemoveAgreement)),
		route("PUT", "/rental-agreements/{agreementId}/file", authorization.AgreementManage, s.putAgreementFile(agreement)),
		route("GET", "/rental-agreements/{agreementId}/file", authorization.AgreementView, s.getAgreementFile(agreement)),
		route("GET", "/societies/{societyId}/parking-places", authorization.ParkingView, s.getParkingPlaces),
		route("POST", "/societies/{societyId}/parking-places", authorization.ParkingManage, endpoint.Make(society, s.AddParkingPlaces)),
		route("PATCH", "/parking-places/{parkingPlaceId}", authorization.ParkingManage, endpoint.Act(place, s.UpdateParkingPlace)),
		route("GET", "/societies/{societyId}/move-requests", authorization.MoveRequestView, endpoint.Page(society, s.MoveRequests)),
		route("POST", "/units/{unitId}/move-requests", authorization.MoveRequestCreate, endpoint.CreateOnce(unit, s.RequestMove)),
		route("GET", "/move-requests/{moveRequestId}", authorization.MoveRequestView, endpoint.Get(request, s.MoveRequest)),
		route("POST", "/move-requests/{moveRequestId}/approve", authorization.MoveRequestDecide, endpoint.Act(request, s.ApproveMove)),
		route("POST", "/move-requests/{moveRequestId}/reject", authorization.MoveRequestDecide, endpoint.Act(request, s.RejectMove)),
		route("POST", "/move-requests/{moveRequestId}/withdraw", authorization.MoveRequestCreate, endpoint.Do(request, s.WithdrawMove)),
	}
}

func (s *Service) getUnits(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseNameCursor(r)
	if err != nil {
		return err
	}
	f := UnitFilter{Search: strings.TrimSpace(r.URL.Query().Get("search"))}
	if b := r.URL.Query().Get("building_id"); b != "" {
		building, err := uuid.Parse(b)
		if err != nil {
			return apperr.BadRequest("building_id is not valid.")
		}
		f.BuildingID = &building
	}
	page, err := s.Units(r.Context(), authorization.FromContext(r.Context()), id, f, c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

func (s *Service) putProof(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "ownershipId", "ownership")
	if err != nil {
		return err
	}
	file, err := document.Receive(w, r)
	if err != nil {
		return err
	}
	if err := s.AttachProof(r.Context(), authorization.FromContext(r.Context()), id, file); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
