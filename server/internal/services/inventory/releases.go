package inventory

import (
	"context"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/imageversion"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/registry"
	"github.com/serversupervisor/server/internal/services/dockerversions"
)

// An agent only reports the version label of a container's image, which may be
// missing or be its base image's. When the server has read the image behind the
// container's digest, what it found is what the inventory says, at read time.

// sourceRegistry is the source of a container version read from its registry.
const sourceRegistry = "registry"

// containerLimit bounds the containers read to count the unknown ones.
const containerLimit = 10000

func (s *Service) applyImageReleases(ctx context.Context, items []models.InventoryComponent) error {
	var digests []string
	for _, c := range items {
		if c.Kind == models.InventoryKindContainer && c.Digest != "" {
			digests = append(digests, registry.TrimDigest(c.Digest))
		}
	}
	if len(digests) == 0 {
		return nil
	}
	releases, err := s.repo.ListImageReleases(ctx, digests)
	if err != nil {
		return err
	}
	idx := dockerversions.IndexReleases(releases)
	for i := range items {
		c := &items[i]
		if c.Kind != models.InventoryKindContainer {
			continue
		}
		// The digest is empty when the section could not be read: the
		// container then stays unknown.
		rel, ok := idx.Get(c.Image, c.Digest)
		if !ok {
			continue
		}
		switch {
		case rel.Version != "":
			version := rel.Version
			c.Version, c.UnknownReason, c.Source = &version, "", sourceRegistry
		case rel.Reason == imageversion.ReasonBaseVersion:
			c.Version, c.UnknownReason, c.Source = nil, "the image only states the version of its base", sourceRegistry
		case rel.Reason == imageversion.ReasonNoVersion:
			c.Version, c.UnknownReason, c.Source = nil, "the image states no version", sourceRegistry
		}
	}
	return nil
}

// countUnknownContainers makes the section's count of unknown versions agree
// with what its components say.
func (s *Service) countUnknownContainers(ctx context.Context, v Viewer, targetID string, sections []models.InventorySection) error {
	for i := range sections {
		sec := &sections[i]
		if sec.Name != models.InventorySectionContainers || sec.Status != models.InventoryOK || sec.Components == 0 {
			continue
		}
		items, err := s.repo.ListInventoryComponents(ctx, database.InventoryFilter{
			HostIDs: v.hostIDs(), TargetID: targetID, Kind: models.InventoryKindContainer, Match: "contains", Limit: containerLimit,
		})
		if err != nil {
			return err
		}
		if err := s.applyImageReleases(ctx, items); err != nil {
			return err
		}
		sec.Unknown = 0
		for _, c := range items {
			if c.Version == nil {
				sec.Unknown++
			}
		}
	}
	return nil
}
