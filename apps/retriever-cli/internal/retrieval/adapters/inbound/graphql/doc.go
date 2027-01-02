// Package graphql is the inbound GraphQL adapter of retriever serve. It binds a loopback listener, guards each request,
// and runs the gqlgen server, whose resolvers call the source use cases and hold no logic of their own.
package graphql
