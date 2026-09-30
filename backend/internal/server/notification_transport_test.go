package server

import (
	"reflect"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/gatewaylink"
)

func TestMergedPushTargetsIncludesDirectAndroidWithoutDuplicatingGatewayPhone(t *testing.T) {
	phoneHash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	otherHash := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	gateway := []gatewaylink.GatewayDevice{{ID: "gateway-phone", TokenHash: phoneHash}}
	direct := []M{{"id": "same-phone", "token_hash": phoneHash}, {"id": "android-phone", "token_hash": otherHash}}
	want := []string{"gateway:gateway-phone", "direct:android-phone"}
	if got := mergedPushTargets(gateway, direct); !reflect.DeepEqual(got, want) {
		t.Fatalf("targets = %v; want %v", got, want)
	}
	if got := mergedPushTargets([]gatewaylink.GatewayDevice{{ID: "old-gateway"}}, direct); !reflect.DeepEqual(got, []string{"gateway:old-gateway"}) {
		t.Fatalf("legacy gateway duplicated a device: %v", got)
	}
}
