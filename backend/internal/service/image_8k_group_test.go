package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestImage8KGroupPriceCacheRoundTrip(t *testing.T) {
	price := 0.81
	groupID := int64(801)
	key := &APIKey{ID: 802, UserID: 803, GroupID: &groupID, Key: "sk-fixture-image-8k", Status: StatusActive,
		User:  &User{ID: 803, Status: StatusActive},
		Group: &Group{ID: groupID, Name: "8K fixture", Platform: PlatformGemini, Status: StatusActive, ImagePrice8K: &price},
	}
	svc := &APIKeyService{}
	payload, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), key)})
	require.NoError(t, err)
	require.Contains(t, string(payload), `"image_price_8k":0.81`)
	var cached APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &cached))
	got, used, err := svc.applyAuthCacheEntry(key.Key, &cached)
	require.NoError(t, err)
	require.True(t, used)
	require.Equal(t, &price, got.Group.GetImagePrice("8K"))
	require.Equal(t, &price, imagePriceConfigFromAPIKey(got).Price8K)
	require.Nil(t, got.Group.GetImagePrice("4K"))
}

func TestImage8KGroupClonePreservesIndependentPrice(t *testing.T) {
	price := 0.81
	original := &Group{Name: "8K fixture", ImagePrice8K: &price}
	clone := cloneGroupForDuplicate(original, "fixture")
	require.Equal(t, original.ImagePrice8K, clone.ImagePrice8K)
	require.NotSame(t, original.ImagePrice8K, clone.ImagePrice8K)
	*clone.ImagePrice8K = 0
	require.Equal(t, 0.81, *original.ImagePrice8K)
}

func TestImage8KPlazaDoesNotInventTier(t *testing.T) {
	legacy := 0.2
	p := &ChannelModelPricing{BillingMode: BillingModeImage, PerRequestPrice: &legacy}
	got := plazaImageDisplayPricing(p, &Group{ImagePrice4K: &legacy})
	for _, tier := range got.Intervals {
		require.NotEqual(t, "8K", tier.TierLabel)
	}
	price := 0.81
	got = plazaImageDisplayPricing(p, &Group{ImagePrice8K: &price})
	found := false
	for _, tier := range got.Intervals {
		if tier.TierLabel == "8K" {
			found = true
			require.Equal(t, &price, tier.PerRequestPrice)
		}
	}
	require.True(t, found)
}
