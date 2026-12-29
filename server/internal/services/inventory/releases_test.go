package inventory

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/imageversion"
	"github.com/serversupervisor/server/internal/models"
)

type releaseRepo struct {
	Repository
	items    []models.InventoryComponent
	releases []models.ImageRelease
}

func (r releaseRepo) ListInventoryComponents(context.Context, database.InventoryFilter) ([]models.InventoryComponent, error) {
	return append([]models.InventoryComponent{}, r.items...), nil
}
func (r releaseRepo) ListImageReleases(context.Context, []string) ([]models.ImageRelease, error) {
	return r.releases, nil
}

func inventoried(name, image, digest string, version *string, reason string) models.InventoryComponent {
	return models.InventoryComponent{
		Kind: models.InventoryKindContainer, Name: name, Image: image, Digest: digest,
		Version: version, UnknownReason: reason, Source: "docker",
	}
}

func TestResolvedImagesPrevailOverTheAgentLabel(t *testing.T) {
	const repo = "registry-1.docker.io/org/"
	r := releaseRepo{
		items: []models.InventoryComponent{
			inventoried("inherited label", "org/a", "sha256:a", ptr("1.30.9"), ""),
			inventoried("no label", "docker.io/org/b", "sha256:b", nil, "the image states no version"),
			inventoried("base only", "org/c", "sha256:c", ptr("24.04"), ""),
			inventoried("registry unreadable", "org/d", "sha256:d", ptr("3.0.0"), ""),
			inventoried("same digest, other repository", "org/e", "sha256:a", ptr("9.0.0"), ""),
			// An unreadable section gives no digest: the container stays unknown.
			inventoried("unreadable section", "org/a", "", nil, "Docker does not answer"),
		},
		releases: []models.ImageRelease{
			{Repository: repo + "a", Digest: "a", Version: "5.15.1"},
			{Repository: repo + "b", Digest: "b", Version: "2.0.0"},
			{Repository: repo + "c", Digest: "c", Reason: imageversion.ReasonBaseVersion},
			{Repository: repo + "d", Digest: "d", Reason: models.UnknownReasonPrivateRegistry},
		},
	}
	s := NewService(r, nil)
	page, err := s.Components(context.Background(), Viewer{}, ComponentQuery{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"5.15.1", "2.0.0", "", "3.0.0", "9.0.0", ""}
	for i, c := range page.Items {
		got := ""
		if c.Version != nil {
			got = *c.Version
		}
		if got != want[i] {
			t.Errorf("%s: %q, want %q", c.Name, got, want[i])
		}
		if (c.Version == nil) == (c.UnknownReason == "") {
			t.Errorf("%s: version and reason disagree: %+v", c.Name, c)
		}
	}
	if page.Items[0].Source != sourceRegistry || page.Items[3].Source != "docker" {
		t.Errorf("sources = %q, %q", page.Items[0].Source, page.Items[3].Source)
	}

	sections := []models.InventorySection{
		{Name: models.InventorySectionContainers, Status: models.InventoryOK, Components: 6, Unknown: 1},
		{Name: models.InventorySectionPackages, Status: models.InventoryOK, Components: 3, Unknown: 2},
	}
	if err := s.countUnknownContainers(context.Background(), Viewer{}, "t", sections); err != nil {
		t.Fatal(err)
	}
	if sections[0].Unknown != 2 || sections[1].Unknown != 2 {
		t.Errorf("unknown counts = %d, %d", sections[0].Unknown, sections[1].Unknown)
	}
}
