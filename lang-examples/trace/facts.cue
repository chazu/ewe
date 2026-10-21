package trace

import "strings"

// Each run projected into the shape an Ewe facts member reads: one field per
// relation, each a list of structs keyed by the relation's parameter names.
facts: {
	for name, run in recorded {
		(name): {
			delete_call: [for x in run if x.request.method == "DELETE" {
				let id = strings.TrimPrefix(x.request.path, "/api/v1/users/")
				step: x.step
				user: x.before.users[id]
			}]
			listed: [for x in run if x.request.method == "GET" for u in x.response.body {
				step: x.step
				id:   u.id
			}]
		}
	}
}
