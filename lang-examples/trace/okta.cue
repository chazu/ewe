package trace

// The user as the twin held it.
#User: {
	id:     string
	status: "STAGED" | "PROVISIONED" | "ACTIVE" | "DEPROVISIONED"
}

// Okta's second DELETE removes a user; the first only deactivates it.
#Deprovisioned: #User & {status: "DEPROVISIONED"}

// One recorded request, its response, and the twin's users just before it.
#Exchange: {
	step: int
	request: {
		method: "GET" | "DELETE"
		path:   string
	}
	response: {
		status: int
		body?:  [...#User]
	}
	before: users: [string]: #User
}
