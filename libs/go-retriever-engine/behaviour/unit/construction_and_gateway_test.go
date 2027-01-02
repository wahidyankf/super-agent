package unit_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// wireWikiDoc is the example wiki spec of the engine's own fixture, copied here so that the bindings read no file. It
// names example hosts and example variables only.
const wireWikiDoc = `version: 1
kind: example-wiki
summary: Reads and writes documents of an example wiki.
endpoint:
  base_path: /v1
  host_suffix:
    - .example.test
auth:
  type: bearer
  credential_env: EXAMPLE_WIKI_API_KEY
limits:
  timeout_seconds: 20
  max_pages: 5
operations:
  - id: example-wiki.docs.list
    summary: List documents.
    access: read
    method: GET
    path: /docs
    params:
      - name: cursor
        type: ID
        in: query
        required: false
        help: The cursor of the next page.
      - name: limit
        type: Limit
        in: query
        required: false
        default: 20
    headers:
      X-Example-Client: retriever
    pagination:
      style: cursor
      max_pages: 5
      cursor_param: cursor
      next_pointer: /next_cursor
    response:
      items: /items
      fields:
        id:
          pointer: /id
        title:
          pointer: /title
    examples:
      - request:
          limit: 20
        response:
          status: 200
          body:
            items:
              - id: doc-1
                title: First document
            next_cursor: null
        expect:
          id: doc-1
          title: First document
  - id: example-wiki.docs.page
    summary: List one page of documents by offset.
    access: read
    method: GET
    path: /docs/page
    params:
      - name: limit
        type: Limit
        in: query
        required: false
        default: 2
      - name: offset
        type: Offset
        in: query
        required: false
        default: 0
    pagination:
      style: offset
      max_pages: 5
      limit_param: limit
      offset_param: offset
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          limit: 2
          offset: 0
        response:
          status: 200
          body:
            items:
              - id: doc-1
              - id: doc-2
        expect:
          id: doc-1
  - id: example-wiki.docs.search
    summary: Search documents, with a note sent in a header.
    access: read
    method: GET
    path: /docs/search
    params:
      - name: note
        type: Text
        in: query
        required: false
        help: A note that is also sent in a header.
    headers:
      X-Example-Note: "{note}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          note: first
        response:
          status: 200
          body:
            id: doc-1
        expect:
          id: doc-1
  - id: example-wiki.docs.get
    summary: Read one document.
    access: read
    method: GET
    path: /docs/{id}
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        title:
          pointer: /title
        body:
          pointer: /body
          convert: markdown-from-html
      markdown: body
      errors:
        "404": not_found
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
            body: <p>Hello</p>
        expect:
          title: First document
          body: <p>Hello</p>
  - id: example-wiki.docs.create
    summary: Create a document.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Name
        in: body
        required: true
      - name: text
        type: Text
        in: body
        required: false
    body:
      title: "{{title}}"
      text: "{{text}}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          title: First document
          text: Hello
        response:
          status: 201
          body:
            id: doc-2
        expect:
          id: doc-2
  - id: example-wiki.collections.list
    summary: List the collections of the wiki.
    access: read
    method: GET
    path: /collections
    role: list-collections
    response:
      items: /items
      fields:
        id:
          pointer: /id
        name:
          pointer: /name
    examples:
      - request: {}
        response:
          status: 200
          body:
            items:
              - id: col-1
                name: Handbook
        expect:
          id: col-1
          name: Handbook
`

// wireGatewayOps are the collection-tree and get-document operations, appended to wireWikiDoc to give the spec the
// roles that CollectionTree and Document need.
const wireGatewayOps = `  - id: example-wiki.collections.tree
    summary: List the documents of one collection.
    access: read
    method: GET
    path: /collections/{collection_id}/docs
    role: collection-tree
    params:
      - name: collection_id
        type: ID
        in: path
        required: true
    response:
      items: /items
      fields:
        id:
          pointer: /id
        title:
          pointer: /title
        url:
          pointer: /url
        depth:
          pointer: /depth
        parent_id:
          pointer: /parent_id
    examples:
      - request:
          collection_id: col-1
        response:
          status: 200
          body:
            items:
              - id: doc-1
                title: First document
                url: https://docs.example.test/doc-1
                depth: 0
                parent_id: null
        expect:
          id: doc-1
  - id: example-wiki.docs.fetch
    summary: Read one document with its Markdown.
    access: read
    method: GET
    path: /documents/{document_id}
    role: get-document
    params:
      - name: document_id
        type: ID
        in: path
        required: true
    response:
      fields:
        id:
          pointer: /id
        title:
          pointer: /title
        url:
          pointer: /url
        markdown:
          pointer: /markdown
        collection_id:
          pointer: /collection_id
    examples:
      - request:
          document_id: doc-1
        response:
          status: 200
          body:
            id: doc-1
            title: First document
            url: https://docs.example.test/doc-1
            markdown: "# Hello"
            collection_id: col-1
        expect:
          id: doc-1
`

// The operations of wireWikiDoc, and one the spec does not declare.
const (
	wireList    = "example-wiki.docs.list"
	wireGet     = "example-wiki.docs.get"
	wireCreate  = "example-wiki.docs.create"
	wireUnknown = "example-wiki.docs.unknown"
)

// The authentication block of wireWikiDoc, which a scenario replaces.
const wireBearerAuth = "auth:\n  type: bearer\n  credential_env: EXAMPLE_WIKI_API_KEY"

// The authentication block for basic authentication.
const wireBasicAuth = "auth:\n  type: basic\n  credential_env: EXAMPLE_WIKI_API_KEY\n  identity_env: EXAMPLE_WIKI_EMAIL"

// wireIdentityName is the example variable that names the identity.
const wireIdentityName = "EXAMPLE_WIKI_EMAIL"

// build is one engine that a scenario builds: what its Given prepared, and what its When got back.
type build struct {
	name      string
	model     *spec.Spec
	source    contract.Source
	ports     engine.Ports
	transport *rebindTransport
	wantErr   error

	eng *engine.Engine
	err error
}

// registerConstructionSteps binds the steps of construction-and-gateway.feature.
func (w *world) registerConstructionSteps(bind *bddsuite.Binder) {
	w.registerEngineSteps(bind)
	w.registerAuthenticationSteps(bind)
	w.registerGatewayReadSteps(bind)
}

func (w *world) registerEngineSteps(bind *bddsuite.Binder) {
	bind.Given(`^the validated example spec and its configured ports$`, w.theExampleSpecAndPorts)
	bind.Then(`^the engine is built and no error is returned$`, w.theEngineIsBuilt)
	bind.Given(`^the validated example spec of kind example-wiki$`, w.aSpecOfKindExampleWiki)
	bind.When(`^the caller builds an engine for the kind jira$`, w.buildsForTheKindJira)
	bind.Given(`^the validated example spec with the host suffix \.example\.test$`, w.aSpecWithTheHostSuffix)
	bind.When(`^the caller builds an engine whose host ends in another domain$`, w.buildsForAnotherDomain)
	bind.Given(`^the validated example spec and a set of ports with one port missing$`, w.portsWithOneMissing)
	bind.Given(`^the validated example spec with basic authentication and no identity port configured$`, w.basicAuthWithoutAnIdentityPort)
	bind.Given(`^a hand-built model with (a partial path slot|a reserved header name in its header list|a pointer that does not start with a slash)$`, w.aHandBuiltModelWithASpecFault)
}

func (w *world) registerAuthenticationSteps(bind *bddsuite.Binder) {
	bind.Given(`^the validated spec with basic authentication and configured identity and key ports$`, w.basicAuthWithBothPorts)
	bind.Then(`^the request carries an authorization header that holds the identity and the key$`, w.theHeaderHoldsIdentityAndKey)
	bind.Given(`^the validated spec with header authentication and a declared header name$`, w.headerAuth)
	bind.Then(`^the request carries the key in the declared header$`, w.theKeyIsInTheDeclaredHeader)
	bind.Given(`^a validated spec whose time limit is (10 seconds|no time limit)$`, w.aSpecWithTheTimeLimit)
	bind.Then(`^the request runs under a time limit of (\d+) seconds$`, w.theRequestRunsUnderTheLimit)
}

func (w *world) registerGatewayReadSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated spec with no list-collections operation$`, w.aSpecWithNoListCollections)
	bind.When(`^the caller lists the collections$`, w.listsTheCollections)
	bind.Given(`^a validated spec with the list-collections and document roles$`, w.aSpecWithTheGatewayRoles)
	bind.Then(`^the result holds the ID and name of each collection, and no parent ID or depth$`, w.theCollectionsHoldIDAndName)
	bind.Given(`^a validated spec whose list-collections read gets a failed reply$`, w.aListWithAFailedReply)
	bind.Then(`^the read returns the error of the failed reply and no collections$`, w.theReplyErrorAndNoCollections)
	bind.Given(`^a validated spec whose list-collections read replies with items that are not a list$`, w.aListWithItemsThatAreNotAList)
	bind.Given(`^the validated example spec$`, w.theExampleSpec)
	bind.When(`^the caller runs a read of an operation id the spec does not declare$`, w.readsAnUndeclaredOperation)
	bind.Given(`^the validated example spec with a write operation$`, w.aSpecWithAWriteOperation)
	bind.When(`^the caller runs the write operation through the read path$`, w.runsTheRead)
	bind.Given(`^a validated read whose field names a converter the engine does not serve$`, w.aReadWithAnUnservedConverter)
}

// addBuild keeps a build of the model with every port, over a transport of its own.
func (w *world) addBuild(name string, model *spec.Spec) (*build, error) {
	source, err := rebindSource()
	if err != nil {
		return nil, err
	}
	transport := rebindReplies(rebindJSON(200, "{}"))
	made := &build{name: name, model: model, source: source, ports: wirePorts(&rebindClock{}, transport), transport: transport}
	w.builds = append(w.builds, made)
	return made, nil
}

// addDocBuild is addBuild for the model of a document.
func (w *world) addDocBuild(doc string) (*build, error) {
	model, err := rebindDoc(doc)
	if err != nil {
		return nil, err
	}
	return w.addBuild("the document", model)
}

// everyBuild runs check on every build, and fails when the scenario prepared none.
func (w *world) everyBuild(check func(*build) error) error {
	if len(w.builds) == 0 {
		return errors.New("the scenario prepared no engine to build")
	}
	for _, b := range w.builds {
		if err := check(b); err != nil {
			return fmt.Errorf("%s: %w", b.name, err)
		}
	}
	return nil
}

func (w *world) buildsTheEngine() error {
	return w.everyBuild(func(b *build) error {
		b.eng, b.err = engine.New(b.model, b.source, b.ports)
		return nil
	})
}

func (w *world) noEngineIsReturned() error {
	return w.everyBuild(func(b *build) error {
		if b.wantErr == nil || !errors.Is(b.err, b.wantErr) {
			return fmt.Errorf("err = %w, want %w", b.err, b.wantErr)
		}
		if b.eng != nil {
			return errors.New("an engine was returned")
		}
		return nil
	})
}

func (w *world) theModelIsRefusedBeforeAnyRequest() error {
	return w.everyBuild(func(built *build) error {
		if _, ok := errors.AsType[*spec.InvalidError](built.err); !ok {
			return fmt.Errorf("err = %w, want the spec refusal", built.err)
		}
		if built.eng != nil {
			return errors.New("an engine was returned for a model that breaks a spec rule")
		}
		if n := len(built.transport.seen()); n != 0 {
			return fmt.Errorf("the refused model sent %d requests, want 0", n)
		}
		return nil
	})
}

func (w *world) theExampleSpecAndPorts() error {
	_, err := w.addDocBuild(wireWikiDoc)
	return err
}

func (w *world) theEngineIsBuilt() error {
	return w.everyBuild(func(b *build) error {
		if b.err != nil {
			return fmt.Errorf("engine.New returned an error, want none: %w", b.err)
		}
		if b.eng == nil {
			return errors.New("engine.New returned no engine")
		}
		return nil
	})
}

func (w *world) aSpecOfKindExampleWiki() error {
	b, err := w.addDocBuild(wireWikiDoc)
	if err != nil {
		return err
	}
	b.wantErr = contract.ErrWrongSourceKind
	return nil
}

// buildsFor points every build at a source of the kind on the endpoint, and builds.
func (w *world) buildsFor(kind, endpoint string) error {
	source, err := wireSource(kind, endpoint)
	if err != nil {
		return err
	}
	for _, b := range w.builds {
		b.source = source
	}
	return w.buildsTheEngine()
}

func (w *world) buildsForTheKindJira() error {
	return w.buildsFor("jira", "https://docs.example.test")
}

func (w *world) aSpecWithTheHostSuffix() error {
	b, err := w.addDocBuild(wireWikiDoc)
	if err != nil {
		return err
	}
	b.wantErr = contract.ErrInvalidEndpoint
	return nil
}

func (w *world) buildsForAnotherDomain() error {
	return w.buildsFor(rebindKind, "https://docs.example.org")
}

func (w *world) portsWithOneMissing() error {
	b, err := w.addDocBuild(wireWikiDoc)
	if err != nil {
		return err
	}
	b.ports.Credentials = nil
	b.wantErr = engine.ErrNotConfigured
	return nil
}

func (w *world) basicAuthWithoutAnIdentityPort() error {
	doc, err := wireReplace(wireWikiDoc, wireBearerAuth, wireBasicAuth)
	if err != nil {
		return err
	}
	b, err := w.addDocBuild(doc)
	if err != nil {
		return err
	}
	b.ports.Identities = nil
	b.wantErr = engine.ErrNotConfigured
	return nil
}

// specFaults are the ways a scenario edits a validated model by hand, so that it breaks one rule of the spec.
func specFaults() map[string]func(op *spec.Operation) {
	return map[string]func(op *spec.Operation){
		"a partial path slot": func(op *spec.Operation) { op.Path = "/docs/x{id}" },
		"a reserved header name in its header list": func(op *spec.Operation) {
			op.Headers = map[string]string{"Authorization": "Bearer other"}
		},
		"a pointer that does not start with a slash": func(op *spec.Operation) { op.Response.Items = "items" },
	}
}

// editedModel returns a copy of the validated model of the document with its first operation edited.
func editedModel(doc string, edit func(*spec.Operation)) (*spec.Spec, error) {
	base, err := rebindDoc(doc)
	if err != nil {
		return nil, err
	}
	model := *base
	ops := append([]spec.Operation(nil), base.Operations...)
	edit(&ops[0])
	model.Operations = ops
	return &model, nil
}

// addFaultyBuild keeps a build of the edited model of the document.
func (w *world) addFaultyBuild(name, doc string, edit func(*spec.Operation)) error {
	model, err := editedModel(doc, edit)
	if err != nil {
		return err
	}
	_, err = w.addBuild(name, model)
	return err
}

func (w *world) aHandBuiltModelWithASpecFault(fault string) error {
	return w.addFaultyBuild(fault, wireWikiDoc, specFaults()[fault])
}

// wikiCall keeps a call of the operation over the document, which lists no documents unless the replies say otherwise.
func (w *world) wikiCall(doc string, op contract.OperationID, args map[string]any) (*call, error) {
	return w.add(doc, op, args, rebindJSON(200, `{"items":[],"next_cursor":null}`))
}

func (w *world) basicAuthWithBothPorts() error {
	doc, err := wireReplace(wireWikiDoc, wireBearerAuth, wireBasicAuth)
	if err != nil {
		return err
	}
	model, err := rebindDoc(doc)
	if err != nil {
		return err
	}
	ref, err := contract.NewIdentityRef(wireIdentityName)
	if err != nil {
		return err
	}
	source, err := rebindSource()
	if err != nil {
		return err
	}
	transport := rebindReplies(rebindJSON(200, `{"items":[],"next_cursor":null}`))
	clock := &rebindClock{}
	eng, err := engine.New(model, source.WithIdentity(ref), wirePorts(clock, transport))
	if err != nil {
		return fmt.Errorf("engine.New: %w", err)
	}
	w.calls = append(w.calls, &call{name: "basic", eng: eng, op: wireList, transport: transport, clock: clock})
	return nil
}

// sentHeader returns the header of the first request of a call that succeeded.
func sentHeader(c *call, name string) (string, error) {
	seen := c.transport.seen()
	if len(seen) == 0 {
		return "", errors.New("the call sent no request")
	}
	return seen[0].header.Get(name), nil
}

// headerIs checks the header of the first request of every call.
func (w *world) headerIs(name, want string) error {
	return w.succeeded(func(c *call) error {
		got, err := sentHeader(c, name)
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("%s = %q, want %q", name, got, want)
		}
		return nil
	})
}

func (w *world) theHeaderHoldsIdentityAndKey() error {
	return w.headerIs("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(rebindIdentity+":"+rebindKey)))
}

func (w *world) headerAuth() error {
	doc, err := wireReplace(wireWikiDoc, wireBearerAuth,
		"auth:\n  type: header\n  credential_env: EXAMPLE_WIKI_API_KEY\n  header_name: X-Example-Key")
	if err != nil {
		return err
	}
	_, err = w.wikiCall(doc, wireList, nil)
	return err
}

func (w *world) theKeyIsInTheDeclaredHeader() error {
	if err := w.headerIs("X-Example-Key", rebindKey); err != nil {
		return err
	}
	// Header authentication sends no authorization header.
	return w.headerIs("Authorization", "")
}

func (w *world) aSpecWithTheTimeLimit(limit string) error {
	from, to := "timeout_seconds: 20", "timeout_seconds: 10"
	if limit == "no time limit" {
		from, to = "limits:\n  timeout_seconds: 20\n", "limits:\n"
	}
	doc, err := wireReplace(wireWikiDoc, from, to)
	if err != nil {
		return err
	}
	_, err = w.wikiCall(doc, wireList, nil)
	return err
}

func (w *world) theRequestRunsUnderTheLimit(seconds int) error {
	return w.succeeded(func(c *call) error {
		limits := c.clock.recordedLimits()
		if len(limits) == 0 {
			return errors.New("the request ran under no time limit")
		}
		for _, d := range limits {
			if int(d.Seconds()) != seconds {
				return fmt.Errorf("time limit = %v, want %d seconds", d, seconds)
			}
		}
		return nil
	})
}

func (w *world) aSpecWithNoListCollections() error {
	doc, err := wireReplace(wireWikiDoc, "    role: list-collections\n", "")
	if err != nil {
		return err
	}
	_, err = w.add(doc, "list-collections", nil, rebindJSON(200, `{"items":[]}`))
	return err
}

func (w *world) listsTheCollections(ctx context.Context) error {
	return w.run(func(c *call) { c.collections, c.err = c.eng.ListCollections(ctx) })
}

// aCollectionsList keeps a collections read over the document that answers with the reply.
func (w *world) aCollectionsList(doc string, reply rebindReply) error {
	_, err := w.add(doc, "list-collections", nil, reply)
	return err
}

func (w *world) aSpecWithTheGatewayRoles() error {
	return w.aCollectionsList(wireWikiDoc+wireGatewayOps, rebindJSON(200, `{"items":[`+
		`{"id":"col-1","name":"Handbook"},`+
		`{"id":"col-2","name":"Archive"}`+
		`]}`))
}

func (w *world) theCollectionsHoldIDAndName() error {
	want := []contract.Collection{{ID: "col-1", Name: "Handbook"}, {ID: "col-2", Name: "Archive"}}
	if n := reflect.TypeFor[contract.Collection]().NumField(); n != 2 {
		return fmt.Errorf("contract.Collection has %d fields, want only the ID and the name", n)
	}
	return w.succeeded(func(c *call) error {
		if !reflect.DeepEqual(c.collections, want) {
			return fmt.Errorf("collections = %+v, want the ID and name of each collection %+v", c.collections, want)
		}
		return nil
	})
}

func (w *world) aListWithAFailedReply() error {
	return w.aCollectionsList(wireWikiDoc, rebindJSON(500, `{"message":"boom"}`))
}

func (w *world) theReplyErrorAndNoCollections() error {
	return w.each(func(c *call) error {
		if c.collections != nil {
			return fmt.Errorf("collections = %v, want none", c.collections)
		}
		return failed(c, contract.ErrUpstreamFailure)
	})
}

func (w *world) aListWithItemsThatAreNotAList() error {
	return w.aCollectionsList(wireWikiDoc, rebindJSON(200, `{"items":{"id":"col-1","name":"Handbook"}}`))
}

func (w *world) theExampleSpec() error {
	_, err := w.add(wireWikiDoc, wireList, nil, rebindJSON(200, "{}"))
	return err
}

func (w *world) readsAnUndeclaredOperation(ctx context.Context) error {
	for _, c := range w.calls {
		c.op = wireUnknown
	}
	return w.runsTheRead(ctx)
}

func (w *world) aSpecWithAWriteOperation() error {
	made, err := w.add(wireWikiDoc, wireCreate, map[string]any{"title": "First document"}, rebindJSON(201, `{"id":"doc-2"}`))
	if err != nil {
		return err
	}
	if !strings.Contains(wireWikiDoc, "access: write") {
		return errors.New("the example spec declares no write operation")
	}
	made.wantErr = contract.ErrWrongOperationClass
	return nil
}

func (w *world) aReadWithAnUnservedConverter() error {
	_, err := w.add(wireWikiDoc, wireGet, map[string]any{"id": "doc-1"}, rebindJSON(200, "{}"))
	return err
}
