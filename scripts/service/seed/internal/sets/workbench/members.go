package workbench

// extraMembers returns collaborator accounts added to the six city orgs
// after the owner org fixtures are seeded. Names follow municipalities in each
// region (e.g. Osaka prefecture cities for Osaka). Some users belong to
// multiple orgs to exercise cross-organization membership in the workbench.
func extraMembers() []ExtraMember {
	return []ExtraMember{
		{
			Email: "sakai@example.com",
			OrgRoles: []ExtraOrgRole{{
				OrgName: "Osaka",
				Projects: []ExtraProjectRole{
					{ProjectName: "Hours Logger", Role: "member"},
					{ProjectName: "Personal Wiki", Role: "viewer"},
				},
			}},
		},
		{
			Email: "kobe@example.com",
			OrgRoles: []ExtraOrgRole{{
				OrgName: "Osaka",
				Projects: []ExtraProjectRole{
					{ProjectName: "Hours Logger", Role: "member"},
				},
			}},
		},
		{
			Email: "nara@example.com",
			OrgRoles: []ExtraOrgRole{
				{
					OrgName: "Osaka",
					Projects: []ExtraProjectRole{
						{ProjectName: "Personal Wiki", Role: "member"},
					},
				},
				{
					OrgName: "Vancouver",
					Projects: []ExtraProjectRole{
						{ProjectName: "Chat App", Role: "viewer"},
					},
				},
			},
		},
		{
			Email: "burnaby@example.com",
			OrgRoles: []ExtraOrgRole{{
				OrgName: "Vancouver",
				Projects: []ExtraProjectRole{
					{ProjectName: "Microservices Cluster", Role: "member"},
					{ProjectName: "Chat App", Role: "member"},
				},
			}},
		},
		{
			Email: "richmond@example.com",
			OrgRoles: []ExtraOrgRole{
				{
					OrgName: "Vancouver",
					Projects: []ExtraProjectRole{
						{ProjectName: "Chat App", Role: "viewer"},
					},
				},
				{
					OrgName: "Alajuela",
					Projects: []ExtraProjectRole{
						{ProjectName: "Kanban Board", Role: "member"},
					},
				},
			},
		},
		{
			Email: "atenas@example.com",
			OrgRoles: []ExtraOrgRole{{
				OrgName: "Alajuela",
				Projects: []ExtraProjectRole{
					{ProjectName: "Kanban Board", Role: "member"},
					{ProjectName: "Todo List", Role: "member"},
				},
			}},
		},
		{
			Email: "grecia@example.com",
			OrgRoles: []ExtraOrgRole{{
				OrgName: "Alajuela",
				Projects: []ExtraProjectRole{
					{ProjectName: "Todo List", Role: "viewer"},
				},
			}},
		},
		{
			Email: "pudong@example.com",
			OrgRoles: []ExtraOrgRole{{
				OrgName: "Shanghai",
				Projects: []ExtraProjectRole{
					{ProjectName: "Personal Notes", Role: "member"},
					{ProjectName: "Expense Tracker", Role: "admin"},
				},
			}},
		},
		{
			Email: "minhang@example.com",
			OrgRoles: []ExtraOrgRole{
				{
					OrgName: "Shanghai",
					Projects: []ExtraProjectRole{
						{ProjectName: "Expense Tracker", Role: "member"},
					},
				},
				{
					OrgName: "Osaka",
					Projects: []ExtraProjectRole{
						{ProjectName: "Hours Logger", Role: "viewer"},
					},
				},
			},
		},
		{
			Email: "bondi@example.com",
			OrgRoles: []ExtraOrgRole{
				{
					OrgName: "Vancouver",
					Projects: []ExtraProjectRole{
						{ProjectName: "Microservices Cluster", Role: "viewer"},
					},
				},
				{
					OrgName: "Shanghai",
					Projects: []ExtraProjectRole{
						{ProjectName: "Personal Notes", Role: "member"},
					},
				},
			},
		},
	}
}
