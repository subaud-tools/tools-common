package wire

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Published layers: a layer a person publishes on billet, kept apart from
// their setup and owned by them alone. It holds numbered versions (1, 2,
// 3, ...; each whole, its files' bytes kept by SHA-256) and the people it
// is offered to or followed by. Billet lets its owner offer it only to
// someone who shares a workspace with them, and checks on every read that
// the reader still does and still follows it or holds an offer.
//
// The layer API, one route per LayerOp: each is a POST to LayerPath(op)
// with the op's request as its JSON body, answered with its response, the
// header X-Billet: 1 on every call, and refusals as an Error body with the
// status StatusOf its code, as the state API's are. The caller is the
// person signed in, or their workspace machine acting as them; layers are
// kempt's alone, so no tool is named.
//
// The owner's ops: mine (LayersMineRequest, LayersMineResponse), put
// (LayerPutRequest, LayerPutResponse: upload links for the blobs billet
// doesn't hold yet), publish (LayerPublishRequest, LayerPublishResponse),
// people (LayerPeopleRequest, LayerPeopleResponse), offer
// (LayerOfferRequest, LayerFollowerResponse) and stop (LayerStopRequest,
// LayerStopResponse).
//
// The reader's ops, each naming the layer by its owner's subject and its
// name (LayerRef): offers (LayerOffersRequest, LayerOffersResponse), follow
// (LayerRef, LayerOfferResponse), copy (LayerRef, LayerVersionResponse),
// leave (LayerRef, LayerLeaveResponse), latest (LayerRef,
// LayerLatestResponse) and version (LayerVersionRequest,
// LayerVersionResponse). A read by someone holding no offer and following
// nothing there is refused CodeNotShared; one by someone who no longer
// shares a workspace with the owner is refused CodeNoSharedWorkspace, and
// their follow ends.
type LayerOp string

// The layer API's ops.
const (
	LayerOpMine    LayerOp = "mine"
	LayerOpPut     LayerOp = "put"
	LayerOpPublish LayerOp = "publish"
	LayerOpPeople  LayerOp = "people"
	LayerOpOffer   LayerOp = "offer"
	LayerOpStop    LayerOp = "stop"
	LayerOpOffers  LayerOp = "offers"
	LayerOpFollow  LayerOp = "follow"
	LayerOpCopy    LayerOp = "copy"
	LayerOpLeave   LayerOp = "leave"
	LayerOpLatest  LayerOp = "latest"
	LayerOpVersion LayerOp = "version"
)

// Values lists the layer ops.
func (LayerOp) Values() []string {
	return []string{string(LayerOpMine), string(LayerOpPut), string(LayerOpPublish), string(LayerOpPeople),
		string(LayerOpOffer), string(LayerOpStop), string(LayerOpOffers), string(LayerOpFollow), string(LayerOpCopy),
		string(LayerOpLeave), string(LayerOpLatest), string(LayerOpVersion)}
}

// LayersPrefix starts every layer API path.
const LayersPrefix = "/api/layers/"

// LayerPath is op's path: /api/layers/{op}.
func LayerPath(op LayerOp) string { return LayersPrefix + string(op) }

// The refusals a reader of a layer gets, both 403.
const (
	// CodeNoSharedWorkspace: the reader and the owner share no workspace
	// (any more), so the layer can't be offered to them or read by them.
	CodeNoSharedWorkspace = "no_shared_workspace"
	// CodeNotShared: the layer isn't offered to the reader, nor followed
	// by them (it never was, or its owner stopped sharing it).
	CodeNotShared = "not_shared"
)

// LayerRefusal is the Error a layer refusal with code answers, with the
// message kempt shows.
func LayerRefusal(code string) *Error {
	switch code {
	case CodeNoSharedWorkspace:
		return &Error{Code: code, Message: "you no longer share a workspace with this layer's owner"}
	case CodeNotShared:
		return &Error{Code: code, Message: "this layer isn't shared with you"}
	}
	return &Error{Code: code}
}

// MaxLayerName is the most characters a layer's name has.
const MaxLayerName = 100

// MaxLayerFiles is the most files one version holds: its record stays
// well under MaxItemData.
const MaxLayerFiles = 1000

var layerName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// CheckLayerName checks a layer's name by kempt's rule for an entry's
// name: letters, digits, _ and -, at most MaxLayerName of them.
// bad_request otherwise.
func CheckLayerName(name string) error {
	if !layerName.MatchString(name) || len(name) > MaxLayerName {
		return &Error{Code: CodeBadRequest, Message: fmt.Sprintf("layer name %q: use letters, digits, _ and -, at most %d", name, MaxLayerName)}
	}
	return nil
}

// LayerFile is one file of a version: its path in the layer (as
// CheckFilePath takes it), the SHA-256 of its bytes (lower-case hex), their
// size and its mode bits. Link is set only on an answer that hands the
// bytes out (copy, version): a GET of it, as FileLink says.
type LayerFile struct {
	Path   string    `json:"path"`
	SHA256 string    `json:"sha256"`
	Size   int64     `json:"size"`
	Mode   uint32    `json:"mode"`
	Link   *FileLink `json:"link,omitempty"`
}

// CheckLayerFiles checks a version's files the same way on every backend:
// one to MaxLayerFiles of them, each path once and good (CheckFilePath), a
// size from 0 to MaxFileBytes, a lower-case hex SHA-256 and no link.
func CheckLayerFiles(files []LayerFile) error {
	if len(files) == 0 {
		return &Error{Code: CodeBadRequest, Message: "a version with no files"}
	}
	if len(files) > MaxLayerFiles {
		return &Error{Code: CodeTooLarge, Message: fmt.Sprintf("%d files, at most %d", len(files), MaxLayerFiles)}
	}
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		if err := CheckFilePath(f.Path); err != nil {
			return err
		}
		if seen[f.Path] {
			return &Error{Code: CodeBadRequest, Message: fmt.Sprintf("%s twice", f.Path)}
		}
		seen[f.Path] = true
		if f.Size < 0 || f.Size > MaxFileBytes {
			return &Error{Code: CodeBadRequest, Message: fmt.Sprintf("%s: a file of %d bytes, at most %d", f.Path, f.Size, MaxFileBytes)}
		}
		if b, err := hex.DecodeString(f.SHA256); err != nil || len(b) != sha256.Size || strings.ToLower(f.SHA256) != f.SHA256 {
			return &Error{Code: CodeBadRequest, Message: fmt.Sprintf("%s: SHA-256 %q is not 64 lower-case hex digits", f.Path, f.SHA256)}
		}
		if f.Link != nil {
			return &Error{Code: CodeBadRequest, Message: f.Path + ": a file to publish carries no link"}
		}
	}
	return nil
}

// PublishedLayer is a published layer's header: its owner (their subject
// on this billet, and their login), its name, its latest version (0 before
// the first publish) and when that was published, and how many people
// follow it or hold an offer of it.
type PublishedLayer struct {
	Owner      string    `json:"owner"`
	OwnerLogin string    `json:"owner_login"`
	Name       string    `json:"name"`
	Latest     int64     `json:"latest"`
	Published  time.Time `json:"published"`
	Followers  int       `json:"followers"`
}

// LayerVersion is one version of a layer: its number, when it was
// published and its files.
type LayerVersion struct {
	Number    int64       `json:"number"`
	Published time.Time   `json:"published"`
	Files     []LayerFile `json:"files"`
}

// The states of a follower: holding an offer, following the layer, or
// having taken a copy of one version.
const (
	LayerOffered   = "offered"
	LayerFollowing = "following"
	LayerCopied    = "copied"
)

// LayerFollower is someone a layer is offered to or followed by, on the
// owner's side: their subject and login, the state (LayerOffered,
// LayerFollowing or LayerCopied), the version they were offered or last
// read, and the workspace they share with the owner.
type LayerFollower struct {
	Person    string `json:"person"`
	Login     string `json:"login"`
	State     string `json:"state"`
	Version   int64  `json:"version"`
	Workspace string `json:"workspace"`
}

// LayerOffer is a layer on the reader's side: its owner (subject and
// login), its name, the version offered or last read, and the reader's
// state.
type LayerOffer struct {
	Owner      string `json:"owner"`
	OwnerLogin string `json:"owner_login"`
	Layer      string `json:"layer"`
	Version    int64  `json:"version"`
	State      string `json:"state"`
}

// LayerPerson is someone the caller may offer a layer to, and the
// workspace they share.
type LayerPerson struct {
	Person    string `json:"person"`
	Login     string `json:"login"`
	Workspace string `json:"workspace"`
}

// LayerRef names a layer from the reader's side: its owner's subject and
// its name.
type LayerRef struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
}

// LayerListing is one of the owner's layers with its followers and offers.
type LayerListing struct {
	Layer  PublishedLayer  `json:"layer"`
	People []LayerFollower `json:"people"`
}

type (
	LayersMineRequest  struct{}
	LayersMineResponse struct {
		Layers []LayerListing `json:"layers"`
	}

	// LayerPutRequest names the files of the version about to be
	// published.
	LayerPutRequest struct {
		Name  string      `json:"name"`
		Files []LayerFile `json:"files"`
	}
	// LayerUpload is a link to PUT the bytes with SHA256 to (FileLink).
	LayerUpload struct {
		SHA256 string   `json:"sha256"`
		Link   FileLink `json:"link"`
	}
	// LayerPutResponse holds an upload for each blob billet lacks, each
	// once.
	LayerPutResponse struct {
		Uploads []LayerUpload `json:"uploads"`
	}

	// LayerPublishRequest publishes version Latest+1 of the caller's layer
	// Name, only while its latest is Latest (condition_failed otherwise),
	// with every file's bytes uploaded (bad_request otherwise).
	LayerPublishRequest struct {
		Name   string      `json:"name"`
		Latest int64       `json:"latest"`
		Files  []LayerFile `json:"files"`
	}
	LayerPublishResponse struct {
		Layer   PublishedLayer `json:"layer"`
		Version LayerVersion   `json:"version"`
	}

	LayerPeopleRequest  struct{}
	LayerPeopleResponse struct {
		People []LayerPerson `json:"people"`
	}

	// LayerOfferRequest offers the caller's layer Name to Person (their
	// subject).
	LayerOfferRequest struct {
		Name   string `json:"name"`
		Person string `json:"person"`
	}
	LayerFollowerResponse struct {
		Follower LayerFollower `json:"follower"`
	}

	// LayerStopRequest stops sharing the caller's layer Name with Person.
	LayerStopRequest struct {
		Name   string `json:"name"`
		Person string `json:"person"`
	}
	LayerStopResponse struct{}

	LayerOffersRequest  struct{}
	LayerOffersResponse struct {
		Offers []LayerOffer `json:"offers"`
	}

	LayerOfferResponse struct {
		Offer LayerOffer `json:"offer"`
	}

	LayerLeaveResponse struct{}

	LayerLatestResponse struct {
		Number    int64     `json:"number"`
		Published time.Time `json:"published"`
	}

	// LayerVersionRequest reads version Number of the layer.
	LayerVersionRequest struct {
		LayerRef
		Number int64 `json:"number"`
	}
	// LayerVersionResponse is a version with a download link on each
	// file.
	LayerVersionResponse struct {
		Version LayerVersion `json:"version"`
	}
)
