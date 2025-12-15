package graph

import (
    "net/http"

    "github.com/graphql-go/handler"
    "github.com/graphql-go/graphql"
)

func NewHTTPHandler(schema graphql.Schema) http.Handler {
    return handler.New(&handler.Config{
        Schema:   &schema,
        Pretty:   true,
        GraphiQL: true,
    })
}
