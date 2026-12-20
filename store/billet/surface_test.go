package billet

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

// The package exports what billet's CLI and a store backend use, and no
// more: once store/vX is tagged, every exported name is API.
func TestTheExportedSurfaceIsWhatCallersUse(t *testing.T) {
	want := []string{
		"Auth", "Auth.Person", "Auth.SetDefault", "Auth.SignIns", "Auth.SignOut", "Auth.StartSignIn", "Auth.WhoAmI",
		"BusyRefusal", "BusyRefusal.Error", "ChangeJoins",
		"Client", "Client.Address", "Client.ApproveLayer", "Client.Call", "Client.CopyLayer", "Client.FollowLayer", "Client.Key", "Client.LatestLayer",
		"Client.LayerFiles", "Client.LayerOffers", "Client.LayerPeople", "Client.LeaveLayer", "Client.MoveLayer", "Client.MyLayers", "Client.OfferLayer", "Client.PublishLayer",
		"Client.StopSharingLayer",
		"Cognito", "CognitoError", "CognitoError.Error", "DoneEjecting", "ErrSignIn", "Join", "Joins", "Joins.For", "Joins.Overlaps", "LayerContent", "LoadJoins", "Machine", "Open", "OpenCollection",
		"PendingSignIn", "PendingSignIn.Finish",
		"Refusal", "Refusal.Error", "Refusal.Unwrap",
		"SaveJoins", "SaveJoinsAt", "Session", "SignIn", "Signer",
		"Store", "Store.Abort", "Store.Approvals", "Store.Approve", "Store.Begin", "Store.Changes", "Store.ChangesAfter", "Store.Close", "Store.Collection", "Store.Digest", "Store.Each", "Store.FeedHeard", "Store.Finish", "Store.Get", "Store.GetFile", "Store.Import", "Store.Name", "Store.OnRefused", "Store.Pointer", "Store.PutFile", "Store.Query", "Store.Repoint", "Store.Send", "Store.SendFile", "Store.SetLogf", "Store.SetPointer", "Store.SetStep", "Store.Take", "Store.Waiting", "Store.Withdraw", "Store.Write", "StoreOptions",
		"Tokens", "ViaAgent",
	}
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				if d.Recv == nil {
					got = append(got, d.Name.Name)
					continue
				}
				recv := d.Recv.List[0].Type
				if s, ok := recv.(*ast.StarExpr); ok {
					recv = s.X
				}
				if id := recv.(*ast.Ident); id.IsExported() {
					got = append(got, id.Name+"."+d.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() {
							got = append(got, s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, n := range s.Names {
							if n.IsExported() {
								got = append(got, n.Name)
							}
						}
					}
				}
			}
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("exported\n%q\nwant\n%q", got, want)
	}
}
