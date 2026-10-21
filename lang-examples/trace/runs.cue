package trace

_ann:        {id: "00u2", status: "ACTIVE"}
_ben:        {id: "00u3", status: "ACTIVE"}
_benRemoved: {id: "00u3", status: "DEPROVISIONED"}

// Recorded runs of the SDK scenario: list users, deactivate _ben, delete _ben,
// list again.
recorded: [string]: [...#Exchange]

recorded: clean: [
	{step: 1, request: {method: "GET", path: "/api/v1/users"}, response: {status: 200, body: [_ann, _ben]}, before: users: {"00u2": _ann, "00u3": _ben}},
	{step: 2, request: {method: "DELETE", path: "/api/v1/users/00u3"}, response: status: 204, before: users: {"00u2": _ann, "00u3": _ben}},
	{step: 3, request: {method: "DELETE", path: "/api/v1/users/00u3"}, response: status: 204, before: users: {"00u2": _ann, "00u3": _benRemoved}},
	{step: 4, request: {method: "GET", path: "/api/v1/users"}, response: {status: 200, body: [_ann]}, before: users: {"00u2": _ann}},
]

// A twin bug: the second DELETE left _ben in the store.
recorded: buggy: [
	{step: 1, request: {method: "GET", path: "/api/v1/users"}, response: {status: 200, body: [_ann, _ben]}, before: users: {"00u2": _ann, "00u3": _ben}},
	{step: 2, request: {method: "DELETE", path: "/api/v1/users/00u3"}, response: status: 204, before: users: {"00u2": _ann, "00u3": _ben}},
	{step: 3, request: {method: "DELETE", path: "/api/v1/users/00u3"}, response: status: 204, before: users: {"00u2": _ann, "00u3": _benRemoved}},
	{step: 4, request: {method: "GET", path: "/api/v1/users"}, response: {status: 200, body: [_ann, _benRemoved]}, before: users: {"00u2": _ann, "00u3": _benRemoved}},
]

// The recorder lost _ben's status before the DELETE.
recorded: unknown: [
	{step: 1, request: {method: "GET", path: "/api/v1/users"}, response: {status: 200, body: [_ann, _ben]}, before: users: {"00u2": _ann, "00u3": _ben}},
	{step: 2, request: {method: "DELETE", path: "/api/v1/users/00u3"}, response: status: 204, before: users: {"00u2": _ann, "00u3": {id: "00u3", status: "ACTIVE" | "DEPROVISIONED"}}},
	{step: 3, request: {method: "GET", path: "/api/v1/users"}, response: {status: 200, body: [_ann, _benRemoved]}, before: users: {"00u2": _ann, "00u3": _benRemoved}},
]
