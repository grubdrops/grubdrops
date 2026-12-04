package twitch

import (
	"encoding/json"
	"testing"

	"github.com/grubdrops/grubdrops/internal/platform"
)

func TestSubsFrom(t *testing.T) {
	const body = `{"currentUser":{"subscriptionBenefits":{"edges":[
{"node":{"tier":"1000","purchasedWithPrime":true,"endsAt":"2026-12-23T15:42:44Z","renewsAt":null,"gift":{"isGift":false,"gifter":null},"user":{"login":"Chan","displayName":"Chan"}}},
{"node":{"tier":"1000","purchasedWithPrime":false,"endsAt":null,"renewsAt":null,"gift":{"isGift":true,"gifter":{"login":"giver","displayName":"Giver"}},"user":{"login":"other","displayName":"Other"}}},
{"node":{"tier":"2000","purchasedWithPrime":false,"endsAt":null,"renewsAt":"2027-01-01T00:00:00Z","gift":null,"user":{"login":"paid","displayName":"Paid"}}}]}}}`
	var resp subsResp
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	subs, err := subsFrom(resp)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 3 {
		t.Fatalf("subs = %+v", subs)
	}
	if subs[0].Channel != "chan" || subs[0].Kind != platform.SubPrime || subs[0].EndsAt.IsZero() {
		t.Fatalf("prime = %+v", subs[0])
	}
	if subs[1].Kind != platform.SubGift || subs[1].Gifter != "Giver" {
		t.Fatalf("gift = %+v", subs[1])
	}
	if subs[2].Kind != platform.SubPaid || subs[2].RenewsAt.IsZero() || subs[2].Tier != "2000" {
		t.Fatalf("paid = %+v", subs[2])
	}
}

func TestSubsFromNoData(t *testing.T) {
	if _, err := subsFrom(subsResp{}); err == nil {
		t.Fatal("want error")
	}
}
