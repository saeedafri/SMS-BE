/* Every screen of the customer app and operator console, traced to the backend. Checked by explainer_test.go: see README.md. */
RELAY.menus = {
 "tenant": [
  {
   "group": "Every page",
   "items": [
    {
     "key": "tenant-shell",
     "label": "Top bar and banners",
     "route": "(every signed-in page)",
     "page": "src/app/(dashboard)/layout.tsx",
     "does": "The frame around every customer page: brand, tenant name, Test/Live toggle, live wallet balance and Sign out, plus the banners for support sessions, live updates, email verification, documents, view-only access, email standing and alerts. The layout asks the backend who you are and what you may use before it draws the sidebar.",
     "actions": [
      "Test/Live toggle",
      "Wallet balance",
      "Sign out",
      "End support session"
     ],
     "starts": "Each page load calls GET /v1/me (the session in Postgres) and GET /v1/wallet/balances; the live-updates banner holds GET /v1/events open through the /api/events proxy.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/me",
       "op": "GetMe",
       "impl": true,
       "file": "internal/api/me.go",
       "stores": [
        "Postgres sessions",
        "Postgres users"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/wallet/balances",
       "op": "ListWalletBalances",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres wallet_balances"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/alerts",
       "op": "GetAlerts",
       "impl": true,
       "file": "internal/api/alerts.go",
       "stores": [
        "Postgres alert_rules"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/conversations",
       "op": "ListConversations",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres conversations"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/capabilities",
       "op": "GetCapabilities",
       "impl": true,
       "file": "internal/api/channels.go",
       "stores": [
        "Postgres tenant_channels",
        "Postgres sender_ids"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/email/sending-health",
       "op": "GetEmailSendingHealth",
       "impl": true,
       "file": "internal/api/email.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse email_events"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/analytics",
       "op": "GetAnalytics",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse message_rollup_hourly"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/billing/usage",
       "op": "GetUsage",
       "impl": true,
       "file": "internal/api/billing.go",
       "stores": [
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/events",
       "op": "streamEvents",
       "impl": "mounted",
       "file": "internal/api/events.go",
       "stores": [
        "Redis tenant events channel"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/impersonation",
       "op": "StopImpersonation",
       "impl": "mounted",
       "file": "internal/api/impersonation.go",
       "stores": [
        "Postgres sessions",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/branding/applied",
       "op": "GetAppliedBranding",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/branding/platform",
       "op": "GetPlatformBranding",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-channel-menus",
     "label": "Channel menus",
     "route": "/templates?channel=X, /campaigns/new?channel=X",
     "page": "src/app/(dashboard)/_components/sidebar.tsx",
     "does": "One sidebar group per channel the tenant owns (SMS, RCS, WhatsApp, Email, Voice), each with Templates and New campaign. New campaign only shows when the operator has switched the channel to live and your role can write campaigns.",
     "actions": [
      "Templates",
      "New campaign"
     ],
     "starts": "The sidebar reads GET /v1/capabilities, which comes from Postgres tenant_channels and sender_ids.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/capabilities",
       "op": "GetCapabilities",
       "impl": true,
       "file": "internal/api/channels.go",
       "stores": [
        "Postgres tenant_channels",
        "Postgres sender_ids"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Overview",
   "items": [
    {
     "key": "tenant-overview",
     "label": "Overview",
     "route": "/overview",
     "page": "src/app/(dashboard)/overview/page.tsx",
     "does": "The home page after sign-in: a daily volume chart, a \"Needs attention\" list (pending registrations, senders and templates, unread conversations) and recent campaigns.",
     "actions": [
      "Daily volume",
      "Needs attention",
      "Recent campaigns"
     ],
     "starts": "Loads GET /v1/analytics from ClickHouse rollups, then the campaign, conversation, registration, sender and template lists from Postgres.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/analytics",
       "op": "GetAnalytics",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse message_rollup_hourly"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns",
       "op": "ListCampaigns",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/conversations",
       "op": "ListConversations",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres conversations"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/registrations",
       "op": "ListRegistrations",
       "impl": true,
       "file": "internal/api/registrations.go",
       "stores": [
        "Postgres registrations"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Clients (resellers)",
   "items": [
    {
     "key": "tenant-reseller-clients",
     "label": "Clients",
     "route": "/reseller/clients",
     "page": "src/app/(dashboard)/reseller/clients/page.tsx",
     "does": "Only for reseller tenants: the list of client accounts the reseller runs, with a create-client form and warnings where a client is priced below cost. None of it is built in the backend yet, so every call answers 404.",
     "actions": [
      "Create client",
      "Below-cost warnings"
     ],
     "starts": "Would start with GET /v1/reseller/clients; the backend has no reseller routes yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/reseller/clients",
       "op": "ListResellerClients",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/reseller/clients",
       "op": "CreateResellerClient",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/reseller/prices/below-cost",
       "op": "ListResellerBelowCost",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-reseller-client",
     "label": "Client messages",
     "route": "/reseller/clients/[id]",
     "page": "src/app/(dashboard)/reseller/clients/[id]/page.tsx",
     "does": "One client's messages, and a button that issues the client owner a temporary password. Not built in the backend yet.",
     "actions": [
      "Messages",
      "Issue temporary password"
     ],
     "starts": "Would start with GET /v1/reseller/clients/{id}; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/reseller/clients/{id}",
       "op": "GetResellerClient",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/reseller/clients/{id}/messages",
       "op": "ListResellerClientMessages",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/reseller/clients/{id}/owner/temporary-password",
       "op": "IssueClientOwnerTemporaryPassword",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-reseller-client-campaigns",
     "label": "Client campaigns",
     "route": "/reseller/clients/[id]/campaigns",
     "page": "src/app/(dashboard)/reseller/clients/[id]/campaigns/page.tsx",
     "does": "The client's campaigns, seen by the reseller. Not built in the backend yet.",
     "actions": [
      "Campaigns"
     ],
     "starts": "Would call GET /v1/reseller/clients/{id}/campaigns; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/reseller/clients/{id}/campaigns",
       "op": "ListResellerClientCampaigns",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-reseller-client-usage",
     "label": "Client usage",
     "route": "/reseller/clients/[id]/usage",
     "page": "src/app/(dashboard)/reseller/clients/[id]/usage/page.tsx",
     "does": "The client's spend and volume. Not built in the backend yet.",
     "actions": [
      "Usage"
     ],
     "starts": "Would call GET /v1/reseller/clients/{id}/usage; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/reseller/clients/{id}/usage",
       "op": "GetResellerClientUsage",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-reseller-client-rates",
     "label": "Client rates",
     "route": "/reseller/clients/[id]/rates",
     "page": "src/app/(dashboard)/reseller/clients/[id]/rates/page.tsx",
     "does": "The prices the reseller charges this client, with their history. Not built in the backend yet.",
     "actions": [
      "Edit prices",
      "History"
     ],
     "starts": "Would call GET /v1/reseller/clients/{id}/prices; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/reseller/clients/{id}/prices",
       "op": "GetResellerClientPrices",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/reseller/clients/{id}/prices",
       "op": "SetResellerClientPrices",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/reseller/clients/{id}/prices/history",
       "op": "ListResellerClientPriceHistory",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-reseller-client-routing",
     "label": "Client routing",
     "route": "/reseller/clients/[id]/routing",
     "page": "src/app/(dashboard)/reseller/clients/[id]/routing/page.tsx",
     "does": "Which of the reseller's routes this client's traffic uses. Not built in the backend yet.",
     "actions": [
      "Pick route"
     ],
     "starts": "Would call GET /v1/reseller/routes and GET /v1/reseller/clients/{id}/route; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/reseller/routes",
       "op": "ListResellerRoutes",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/reseller/clients/{id}/route",
       "op": "GetResellerClientRoute",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/reseller/clients/{id}/route",
       "op": "SetResellerClientRoute",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-reseller-client-access",
     "label": "Client access",
     "route": "/reseller/clients/[id]/access",
     "page": "src/app/(dashboard)/reseller/clients/[id]/access/page.tsx",
     "does": "Which feature areas the client may open or only read. Not built in the backend yet.",
     "actions": [
      "Grant areas"
     ],
     "starts": "Would call GET /v1/grants/catalogue and GET /v1/reseller/clients/{id}/grants; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/grants/catalogue",
       "op": "GetGrantCatalogue",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/reseller/clients/{id}/grants",
       "op": "GetResellerClientGrants",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/reseller/clients/{id}/grants",
       "op": "UpdateResellerClientGrants",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Campaigns",
   "items": [
    {
     "key": "tenant-campaigns",
     "label": "Campaigns",
     "route": "/campaigns",
     "page": "src/app/(dashboard)/campaigns/page.tsx",
     "does": "Every campaign with its status and delivery counts. An empty account sees \"Send your first campaign\".",
     "actions": [
      "New campaign"
     ],
     "starts": "Loads with GET /v1/campaigns from Postgres campaigns; the counts come from ClickHouse campaign_counts.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/campaigns",
       "op": "ListCampaigns",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      }
     ]
    },
    {
     "key": "tenant-campaign-new",
     "label": "New campaign",
     "route": "/campaigns/new",
     "page": "src/app/(dashboard)/campaigns/new/page.tsx",
     "does": "A six-step wizard: channel and country, message, audience, fallback, schedule, then review and send. On send the backend checks every recipient against the send gate, holds the money, writes the messages to ClickHouse and sends them in pages of 500 in the background.",
     "actions": [
      "Channel and country",
      "Message",
      "Audience",
      "Fallback",
      "Schedule",
      "Review and send",
      "Test send",
      "Cost estimate"
     ],
     "starts": "The review step calls POST /v1/campaigns/estimate; Send calls POST /v1/campaigns, which writes Postgres campaigns and the wallet hold, then ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/rcs/agents",
       "op": "ListRcsAgents",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/registrations",
       "op": "ListRegistrations",
       "impl": true,
       "file": "internal/api/registrations.go",
       "stores": [
        "Postgres registrations"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contact-lists",
       "op": "ListContactLists",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contact-lists/{id}",
       "op": "GetContactList",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/contact-lists/{id}",
       "op": "UpdateContactList",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/contacts/import",
       "op": "ImportContacts",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contacts",
        "Postgres contact_lists",
        "Postgres contact_list_members",
        "Postgres suppressions",
        "Postgres idempotency_keys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/lookups/batch",
       "op": "LookupNumbers",
       "impl": true,
       "file": "internal/api/lookups.go",
       "stores": [
        "Postgres number_lookups"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/contacts/consent",
       "op": "RecordContactConsent",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_consent_records"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/links/config",
       "op": "GetLinkConfig",
       "impl": "mounted",
       "file": "internal/api/links.go",
       "stores": [
        "Postgres link_domains"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/pricing",
       "op": "ListPricing",
       "impl": true,
       "file": "internal/api/pricing.go",
       "stores": [
        "Postgres pricing_rates",
        "Postgres rate_overrides"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/wallet/balances",
       "op": "ListWalletBalances",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres wallet_balances"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/campaigns/estimate",
       "op": "EstimateCampaign",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres templates",
        "Postgres contact_list_members",
        "Postgres pricing_rates"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/messages/test",
       "op": "SendTestMessages",
       "impl": "mounted",
       "file": "internal/api/test_send.go",
       "stores": [
        "Redis send rate",
        "ClickHouse messages",
        "Carrier SMPP bind"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sending-availability",
       "op": "GetSendingAvailability",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/campaigns",
       "op": "CreateCampaign",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "Postgres wallet_ledger",
        "ClickHouse messages",
        "ClickHouse campaign_counts",
        "Redis send rate"
       ]
      }
     ]
    },
    {
     "key": "tenant-campaign-detail",
     "label": "Campaign detail",
     "route": "/campaigns/[id]",
     "page": "src/app/(dashboard)/campaigns/[id]/page.tsx",
     "does": "Progress and delivery for one campaign, its messages, and the actions: pause, resume, cancel (the pages not yet sent are dropped), retry the failed ones as a new campaign, send in batches (drip) and tracked links.",
     "actions": [
      "Pause",
      "Resume",
      "Cancel",
      "Retry failed",
      "Send in batches",
      "Tracked links",
      "Export"
     ],
     "starts": "Loads with GET /v1/campaigns/{id} (Postgres campaigns, ClickHouse campaign_counts) and GET /v1/campaigns/{id}/messages from ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}",
       "op": "GetCampaign",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}/messages",
       "op": "ListCampaignMessages",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}/recipients",
       "op": "ListCampaignRecipients",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres contacts",
        "ClickHouse messages"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/campaigns/{id}/pause",
       "op": "PauseCampaign",
       "impl": true,
       "file": "internal/api/campaign_halt.go",
       "stores": [
        "Postgres campaigns",
        "Postgres user_activity"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/campaigns/{id}/resume",
       "op": "ResumeCampaign",
       "impl": true,
       "file": "internal/api/campaign_halt.go",
       "stores": [
        "Postgres campaigns",
        "Postgres user_activity"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/campaigns/{id}/cancel",
       "op": "CancelCampaign",
       "impl": true,
       "file": "internal/api/campaign_halt.go",
       "stores": [
        "Postgres campaigns",
        "Postgres user_activity"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}/drip",
       "op": "GetCampaignDrip",
       "impl": "mounted",
       "file": "internal/api/campaign_drip.go",
       "stores": [
        "Postgres campaigns"
       ]
      },
      {
       "m": "PUT",
       "p": "/v1/campaigns/{id}/drip",
       "op": "PutCampaignDrip",
       "impl": "mounted",
       "file": "internal/api/campaign_drip.go",
       "stores": [
        "Postgres campaigns"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/links",
       "op": "ListShortLinks",
       "impl": "mounted",
       "file": "internal/api/links.go",
       "stores": [
        "Postgres short_links"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/links",
       "op": "CreateShortLink",
       "impl": "mounted",
       "file": "internal/api/links.go",
       "stores": [
        "Postgres short_links"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/links/bulk",
       "op": "CreateShortLinksBulk",
       "impl": "mounted",
       "file": "internal/api/links.go",
       "stores": [
        "Postgres short_links"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/links/clicks",
       "op": "ListLinkClicks",
       "impl": "mounted",
       "file": "internal/api/links.go",
       "stores": [
        "Postgres link_clicks"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/links/stats",
       "op": "GetLinkStats",
       "impl": "mounted",
       "file": "internal/api/links.go",
       "stores": [
        "Postgres short_links",
        "Postgres link_clicks"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/campaigns",
       "op": "CreateCampaign",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "Postgres wallet_ledger",
        "ClickHouse messages",
        "ClickHouse campaign_counts",
        "Redis send rate"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/wallet/balances",
       "op": "ListWalletBalances",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres wallet_balances"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}/messages/export",
       "op": "ExportCampaignMessages",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-campaign-recipients",
     "label": "Recipients",
     "route": "/campaigns/[id]/recipients",
     "page": "src/app/(dashboard)/campaigns/[id]/recipients/page.tsx",
     "does": "A paged list of who the campaign went to and what happened to each message.",
     "actions": [
      "Page through"
     ],
     "starts": "Loads with GET /v1/campaigns/{id}/recipients, which joins Postgres contacts with ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}",
       "op": "GetCampaign",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}/recipients",
       "op": "ListCampaignRecipients",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres contacts",
        "ClickHouse messages"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Automation",
   "items": [
    {
     "key": "tenant-automation",
     "label": "Journeys",
     "route": "/automation",
     "page": "src/app/(dashboard)/automation/page.tsx",
     "does": "Automated journeys that send a sequence of messages to a list, with their state. The journey engine in the backend enrolls contacts and sends each step through the same send path as a campaign.",
     "actions": [
      "New journey",
      "Pause",
      "Resume",
      "Archive",
      "Unarchive",
      "Chatbots"
     ],
     "starts": "Loads with GET /v1/automation/journeys from Postgres journeys.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/automation/journeys",
       "op": "ListJourneys",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/pause",
       "op": "PauseJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/resume",
       "op": "ResumeJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/activate",
       "op": "ActivateJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys",
        "Postgres journey_enrollments"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/archive",
       "op": "ArchiveJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/unarchive",
       "op": "UnarchiveJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contact-lists",
       "op": "ListContactLists",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      }
     ]
    },
    {
     "key": "tenant-automation-new",
     "label": "New journey",
     "route": "/automation/new",
     "page": "src/app/(dashboard)/automation/new/page.tsx",
     "does": "Build a journey: pick the trigger list, then add send steps and wait steps and put them in order.",
     "actions": [
      "Add send step",
      "Add wait step",
      "Move up",
      "Move down",
      "Remove",
      "Save"
     ],
     "starts": "Save calls POST /v1/automation/journeys, which writes Postgres journeys.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/automation/journeys",
       "op": "CreateJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contact-lists",
       "op": "ListContactLists",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      }
     ]
    },
    {
     "key": "tenant-automation-detail",
     "label": "Journey detail",
     "route": "/automation/[id]",
     "page": "src/app/(dashboard)/automation/[id]/page.tsx",
     "does": "A journey's steps and the messages it has sent, with its state controls.",
     "actions": [
      "Edit",
      "Activate",
      "Pause",
      "Resume",
      "Archive"
     ],
     "starts": "Loads with GET /v1/automation/journeys/{id} (Postgres journeys, journey_enrollments) and GET /v1/messages from ClickHouse.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/automation/journeys/{id}",
       "op": "GetJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys",
        "Postgres journey_enrollments"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/activate",
       "op": "ActivateJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys",
        "Postgres journey_enrollments"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/pause",
       "op": "PauseJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/resume",
       "op": "ResumeJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/archive",
       "op": "ArchiveJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/automation/journeys/{id}/unarchive",
       "op": "UnarchiveJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/messages",
       "op": "ListMessages",
       "impl": true,
       "file": "internal/api/messages.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse email_events"
       ]
      }
     ]
    },
    {
     "key": "tenant-automation-edit",
     "label": "Edit journey",
     "route": "/automation/[id]/edit",
     "page": "src/app/(dashboard)/automation/[id]/edit/page.tsx",
     "does": "Change the steps of an existing journey.",
     "actions": [
      "Save"
     ],
     "starts": "Loads with GET /v1/automation/journeys/{id}; Save calls PATCH on the same path.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/automation/journeys/{id}",
       "op": "GetJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys",
        "Postgres journey_enrollments"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/automation/journeys/{id}",
       "op": "UpdateJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contact-lists",
       "op": "ListContactLists",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      }
     ]
    },
    {
     "key": "tenant-chatbots",
     "label": "Chatbots",
     "route": "/automation/chatbots",
     "page": "src/app/(dashboard)/automation/chatbots/page.tsx",
     "does": "Keyword chatbots: when an inbound message matches a keyword, the backend replies with a template. Redis keeps a cooldown so one person does not get the same reply twice in a row.",
     "actions": [
      "New chatbot",
      "Edit",
      "Delete"
     ],
     "starts": "Loads with GET /v1/chatbots from Postgres chatbot_flows.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/chatbots",
       "op": "ListChatbots",
       "impl": "mounted",
       "file": "internal/api/chatbots.go",
       "stores": [
        "Postgres chatbot_flows"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/chatbots/{id}",
       "op": "GetChatbot",
       "impl": "mounted",
       "file": "internal/api/chatbots.go",
       "stores": [
        "Postgres chatbot_flows"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/chatbots",
       "op": "CreateChatbot",
       "impl": "mounted",
       "file": "internal/api/chatbots.go",
       "stores": [
        "Postgres chatbot_flows"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/chatbots/{id}",
       "op": "UpdateChatbot",
       "impl": "mounted",
       "file": "internal/api/chatbots.go",
       "stores": [
        "Postgres chatbot_flows"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/chatbots/{id}",
       "op": "DeleteChatbot",
       "impl": "mounted",
       "file": "internal/api/chatbots.go",
       "stores": [
        "Postgres chatbot_flows"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Inbox",
   "items": [
    {
     "key": "tenant-inbox",
     "label": "Inbox",
     "route": "/inbox",
     "page": "src/app/(dashboard)/inbox/page.tsx",
     "does": "Two-way conversations started by replies from customers, with search and filters. The unread count also shows as a badge in the sidebar.",
     "actions": [
      "Search",
      "Filters",
      "Canned replies"
     ],
     "starts": "Loads with GET /v1/conversations from Postgres conversations.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/conversations",
       "op": "ListConversations",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres conversations"
       ]
      }
     ]
    },
    {
     "key": "tenant-conversation",
     "label": "Conversation",
     "route": "/inbox/[id]",
     "page": "src/app/(dashboard)/inbox/[id]/page.tsx",
     "does": "One conversation thread. A reply is priced, charged to the wallet and sent through the channel provider; assigning, notes and canned replies are not built in the backend yet.",
     "actions": [
      "Reply",
      "Mark read",
      "Close",
      "Reopen",
      "Assign",
      "Notes",
      "Canned replies"
     ],
     "starts": "Loads with GET /v1/conversations/{id}; Reply calls POST /v1/conversations/{id}/reply, which writes Postgres conversation_messages and the ledger.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/conversations/{id}",
       "op": "GetConversation",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres conversations",
        "Postgres conversation_messages"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/conversations/{id}/reply",
       "op": "ReplyToConversation",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres conversation_messages",
        "Postgres wallet_ledger",
        "Carrier channel provider"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/conversations/{id}/read",
       "op": "MarkConversationRead",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres conversations"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/conversations/{id}/close",
       "op": "CloseConversation",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres conversations"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/conversations/{id}/reopen",
       "op": "ReopenConversation",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres conversations"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/conversations/{id}/assign",
       "op": "AssignConversation",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/conversations/{id}/notes",
       "op": "ListConversationNotes",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/conversations/{id}/notes",
       "op": "AddConversationNote",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/canned-replies",
       "op": "ListCannedReplies",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-canned-replies",
     "label": "Canned replies",
     "route": "/inbox/canned-replies",
     "page": "src/app/(dashboard)/inbox/canned-replies/page.tsx",
     "does": "Saved answers agents can drop into a reply. The page exists but the backend has no canned-reply routes yet.",
     "actions": [
      "New reply",
      "Edit",
      "Delete"
     ],
     "starts": "Would start with GET /v1/canned-replies; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/canned-replies",
       "op": "ListCannedReplies",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/canned-replies",
       "op": "AddCannedReply",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PATCH",
       "p": "/v1/canned-replies/{id}",
       "op": "UpdateCannedReply",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "DELETE",
       "p": "/v1/canned-replies/{id}",
       "op": "DeleteCannedReply",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Audience",
   "items": [
    {
     "key": "tenant-audience",
     "label": "Lists",
     "route": "/audience",
     "page": "src/app/(dashboard)/audience/page.tsx",
     "does": "Contact lists and contacts, with links to import, the suppression list and the consent register.",
     "actions": [
      "New list",
      "Import contacts",
      "Suppression list",
      "Consent register"
     ],
     "starts": "Loads with GET /v1/contact-lists and GET /v1/contacts from Postgres.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/contact-lists",
       "op": "ListContactLists",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/contact-lists",
       "op": "CreateContactList",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contacts",
       "op": "ListContacts",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contacts",
        "Postgres contact_list_members",
        "Postgres number_lookups"
       ]
      }
     ]
    },
    {
     "key": "tenant-audience-import",
     "label": "Import contacts",
     "route": "/audience/import",
     "page": "src/app/(dashboard)/audience/import/page.tsx",
     "does": "Upload a file of numbers. The backend validates each row, drops duplicates and suppressed numbers, and reports how many were valid, invalid or duplicates; a number lookup can show line types first. Chunked upload for a million rows or more is not built yet.",
     "actions": [
      "Upload file",
      "Check line types",
      "Cancel upload"
     ],
     "starts": "Import calls POST /v1/contacts/import, which writes Postgres contacts and contact_list_members in one transaction keyed by an idempotency key.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/contacts/import",
       "op": "ImportContacts",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contacts",
        "Postgres contact_lists",
        "Postgres contact_list_members",
        "Postgres suppressions",
        "Postgres idempotency_keys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/lookups/batch",
       "op": "LookupNumbers",
       "impl": true,
       "file": "internal/api/lookups.go",
       "stores": [
        "Postgres number_lookups"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contact-lists",
       "op": "ListContactLists",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/capabilities",
       "op": "GetCapabilities",
       "impl": true,
       "file": "internal/api/channels.go",
       "stores": [
        "Postgres tenant_channels",
        "Postgres sender_ids"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/contacts/import/uploads",
       "op": "CreateImportUpload",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/contacts/import/uploads/{id}",
       "op": "GetImportUpload",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/contacts/import/uploads/{id}/parts/{part}",
       "op": "PutImportPart",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/contacts/import/uploads/{id}/commit",
       "op": "CommitImportUpload",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "DELETE",
       "p": "/v1/contacts/import/uploads/{id}",
       "op": "CancelImportUpload",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-audience-list",
     "label": "List detail",
     "route": "/audience/lists/[id]",
     "page": "src/app/(dashboard)/audience/lists/[id]/page.tsx",
     "does": "One list's contacts, with filters, editing, consent records and number lookups. Deleting a contact is not built in the backend yet.",
     "actions": [
      "Rename",
      "Delete list",
      "Edit contact",
      "Remove from list",
      "Record consent",
      "Look up number"
     ],
     "starts": "Loads with GET /v1/contact-lists/{id} and GET /v1/contacts from Postgres.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/contact-lists/{id}",
       "op": "GetContactList",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contacts",
       "op": "ListContacts",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contacts",
        "Postgres contact_list_members",
        "Postgres number_lookups"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/contact-lists/{id}",
       "op": "UpdateContactList",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/contact-lists/{id}",
       "op": "DeleteContactList",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_lists"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/contact-lists/{id}/members/{contactId}",
       "op": "RemoveContactListMember",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_list_members"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/contacts/{id}",
       "op": "UpdateContact",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contacts"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/contacts/consent",
       "op": "RecordContactConsent",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contact_consent_records"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/lookups",
       "op": "LookupNumber",
       "impl": true,
       "file": "internal/api/lookups.go",
       "stores": [
        "Postgres number_lookups"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/contacts/{id}",
       "op": "DeleteContact",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-suppressions",
     "label": "Suppression list",
     "route": "/audience/suppressions",
     "page": "src/app/(dashboard)/audience/suppressions/page.tsx",
     "does": "Numbers and addresses that must never be messaged, for example after a STOP reply. The send gate checks this list before every message.",
     "actions": [
      "Add",
      "Remove"
     ],
     "starts": "Loads with GET /v1/suppressions from Postgres suppressions.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/suppressions",
       "op": "ListSuppressions",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres suppressions"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/suppressions",
       "op": "AddSuppressions",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres suppressions"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/suppressions/{identity}",
       "op": "RemoveSuppression",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres suppressions"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/consent-forms",
       "op": "ListConsentForms",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-consent",
     "label": "Consent register",
     "route": "/audience/consent",
     "page": "src/app/(dashboard)/audience/consent/page.tsx",
     "does": "A dated record of who agreed to receive messages, with an export as proof. The consent-event routes are not built in the backend yet.",
     "actions": [
      "Date filter",
      "Export proof"
     ],
     "starts": "Would start with GET /v1/consent-events; only GET /v1/contacts answers today.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/consent-events",
       "op": "ListConsentEvents",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/consent-events/export",
       "op": "ExportConsentEvents",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/contacts",
       "op": "ListContacts",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contacts",
        "Postgres contact_list_members",
        "Postgres number_lookups"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Compliance",
   "items": [
    {
     "key": "tenant-compliance",
     "label": "Readiness",
     "route": "/compliance",
     "page": "src/app/(dashboard)/compliance/page.tsx",
     "does": "Owners and admins see a matrix of what is registered per country and channel (for India, the TRAI DLT entity, headers and templates) and what is still missing before sending.",
     "actions": [
      "Readiness matrix"
     ],
     "starts": "Loads with GET /v1/registrations from Postgres registrations, plus senders, templates, RCS agents and campaigns.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/registrations",
       "op": "ListRegistrations",
       "impl": true,
       "file": "internal/api/registrations.go",
       "stores": [
        "Postgres registrations"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/rcs/agents",
       "op": "ListRcsAgents",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns",
       "op": "ListCampaigns",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      }
     ]
    },
    {
     "key": "tenant-compliance-country",
     "label": "Country registration",
     "route": "/compliance/[country]",
     "page": "src/app/(dashboard)/compliance/[country]/page.tsx",
     "does": "The registration forms for one country's rules: India DLT (principal entity, telemarketer mapping, header, template, approved links), US 10DLC, UK and UAE. Each submission waits for an operator to approve it.",
     "actions": [
      "Principal entity",
      "Telemarketer mapping",
      "Header",
      "DLT template",
      "Add link"
     ],
     "starts": "Submitting calls POST /v1/registrations, which writes a pending row to Postgres registrations for the approvals queue.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/registrations",
       "op": "ListRegistrations",
       "impl": true,
       "file": "internal/api/registrations.go",
       "stores": [
        "Postgres registrations"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/registrations",
       "op": "CreateRegistration",
       "impl": true,
       "file": "internal/api/registrations.go",
       "stores": [
        "Postgres registrations"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Senders",
   "items": [
    {
     "key": "tenant-senders",
     "label": "Senders",
     "route": "/senders",
     "page": "src/app/(dashboard)/senders/page.tsx",
     "does": "Every sender identity: SMS headers, email domains (with a DNS check), WhatsApp numbers with their quality and limits, and voice numbers. A new sender waits for operator approval before it can send.",
     "actions": [
      "Register sender",
      "Edit",
      "Delete",
      "Check DNS",
      "Verify by call",
      "RCS agents",
      "Connect WhatsApp"
     ],
     "starts": "Loads with GET /v1/sender-ids from Postgres sender_ids, with recent volume from ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids/{id}",
       "op": "GetSenderId",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/sender-ids",
       "op": "CreateSenderId",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "Postgres sender_dns_records"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/sender-ids/{id}",
       "op": "UpdateSenderId",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/sender-ids/{id}",
       "op": "DeleteSenderId",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "Postgres campaigns",
        "Postgres journeys",
        "Postgres templates",
        "Postgres verify_services"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/sender-ids/{id}/verify-dns",
       "op": "VerifyEmailDns",
       "impl": true,
       "file": "internal/api/email.go",
       "stores": [
        "Postgres sender_dns_records"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/sender-ids/{id}/voice-call",
       "op": "RequestVoiceCall",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/sender-ids/{id}/voice-code",
       "op": "ConfirmVoiceCode",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/email/sending-health",
       "op": "GetEmailSendingHealth",
       "impl": true,
       "file": "internal/api/email.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse email_events"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/rcs/agents",
       "op": "ListRcsAgents",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/registrations",
       "op": "ListRegistrations",
       "impl": true,
       "file": "internal/api/registrations.go",
       "stores": [
        "Postgres registrations"
       ]
      }
     ]
    },
    {
     "key": "tenant-connect-whatsapp",
     "label": "Connect WhatsApp",
     "route": "/senders/connect-whatsapp",
     "page": "src/app/(dashboard)/senders/connect-whatsapp/page.tsx",
     "does": "Meta's Embedded Signup: the customer signs in to Meta, picks a business number, and the backend stores the sealed access token and the new WhatsApp sender.",
     "actions": [
      "Continue with Facebook",
      "Verify setup"
     ],
     "starts": "Starts with GET /v1/whatsapp/embedded-signup/config, then POST /v1/whatsapp/embedded-signup/complete writes Postgres sender_ids and wa_onboardings.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/whatsapp/embedded-signup/config",
       "op": "GetWaEmbeddedSignupConfig",
       "impl": true,
       "file": "internal/api/whatsapp.go",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/whatsapp/embedded-signup/complete",
       "op": "CompleteWaEmbeddedSignup",
       "impl": true,
       "file": "internal/api/whatsapp.go",
       "stores": [
        "Postgres sender_ids",
        "Postgres wa_onboardings",
        "Carrier Meta Graph API"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids/{id}",
       "op": "GetSenderId",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/sender-ids/{id}/verify-setup",
       "op": "VerifyWaSetup",
       "impl": true,
       "file": "internal/api/whatsapp.go",
       "stores": [
        "Postgres sender_ids",
        "Carrier Meta Graph API"
       ]
      }
     ]
    },
    {
     "key": "tenant-rcs-agents",
     "label": "RCS agents",
     "route": "/senders/agents",
     "page": "src/app/(dashboard)/senders/agents/page.tsx",
     "does": "RCS business agents (the branded sender on a phone) and their state on each carrier.",
     "actions": [
      "Create agent"
     ],
     "starts": "Loads with GET /v1/rcs/agents from Postgres rcs_agents.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/rcs/agents",
       "op": "ListRcsAgents",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      }
     ]
    },
    {
     "key": "tenant-rcs-agent-new",
     "label": "New RCS agent",
     "route": "/senders/agents/new",
     "page": "src/app/(dashboard)/senders/agents/new/page.tsx",
     "does": "Start an agent as a draft with its name and brand.",
     "actions": [
      "Create draft and continue"
     ],
     "starts": "Calls POST /v1/rcs/agents, which writes a draft row to Postgres rcs_agents.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/rcs/agents",
       "op": "CreateRcsAgent",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      }
     ]
    },
    {
     "key": "tenant-rcs-agent",
     "label": "RCS agent detail",
     "route": "/senders/agents/[id]",
     "page": "src/app/(dashboard)/senders/agents/[id]/page.tsx",
     "does": "Brand identity, verification and carrier launches for one agent. Verification goes to the operator for approval; then the agent is launched carrier by carrier, and a reach check asks the carrier which numbers can receive RCS.",
     "actions": [
      "Submit verification",
      "Launch on carrier",
      "Check reach"
     ],
     "starts": "Loads with GET /v1/rcs/agents/{id}; Check reach calls POST /v1/rcs/capabilities, which asks the RCS carrier.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/rcs/agents/{id}",
       "op": "GetRcsAgent",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/media",
       "op": "UploadMedia",
       "impl": true,
       "file": "internal/api/media.go",
       "stores": [
        "Postgres media_assets",
        "Disk media store"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/rcs/agents/{id}/verification",
       "op": "SubmitRcsAgentVerification",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents",
        "Postgres media_assets"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/rcs/agents/{id}/launch",
       "op": "LaunchRcsAgentOnCarrier",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agent_carrier_launches"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/rcs/capabilities",
       "op": "CheckRcsCapabilities",
       "impl": true,
       "file": "internal/api/rcs_capabilities.go",
       "stores": [
        "Postgres rcs_agents",
        "Carrier RCS capability check"
       ]
      }
     ]
    },
    {
     "key": "tenant-rcs-agent-edit",
     "label": "Edit RCS agent",
     "route": "/senders/agents/[id]/edit",
     "page": "src/app/(dashboard)/senders/agents/[id]/edit/page.tsx",
     "does": "Change an agent's brand details and images.",
     "actions": [
      "Save",
      "Upload logo"
     ],
     "starts": "Loads with GET /v1/rcs/agents/{id}; Save calls PATCH on the same path.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/rcs/agents/{id}",
       "op": "GetRcsAgent",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/rcs/agents/{id}",
       "op": "UpdateRcsAgent",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/media",
       "op": "UploadMedia",
       "impl": true,
       "file": "internal/api/media.go",
       "stores": [
        "Postgres media_assets",
        "Disk media store"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Templates",
   "items": [
    {
     "key": "tenant-templates",
     "label": "Templates",
     "route": "/templates",
     "page": "src/app/(dashboard)/templates/page.tsx",
     "does": "Approved message templates per channel, with preview and WhatsApp standing. For India SMS every send must quote a registered template; RCS templates are registered with the carrier from here.",
     "actions": [
      "New template",
      "Preview",
      "Edit",
      "Delete",
      "Register with carrier"
     ],
     "starts": "Loads with GET /v1/templates from Postgres templates.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates/{id}",
       "op": "GetTemplate",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/templates/{id}",
       "op": "UpdateTemplate",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/templates/{id}",
       "op": "DeleteTemplate",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/templates/{id}/carrier-registration",
       "op": "RegisterTemplateWithCarrier",
       "impl": true,
       "file": "internal/api/rcs_template_registration.go",
       "stores": [
        "Postgres templates",
        "Postgres rcs_agent_carrier_launches",
        "Carrier RCS vendor API"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/media",
       "op": "UploadMedia",
       "impl": true,
       "file": "internal/api/media.go",
       "stores": [
        "Postgres media_assets",
        "Disk media store"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/registrations",
       "op": "ListRegistrations",
       "impl": true,
       "file": "internal/api/registrations.go",
       "stores": [
        "Postgres registrations"
       ]
      }
     ]
    },
    {
     "key": "tenant-template-new",
     "label": "New template",
     "route": "/templates/new",
     "page": "src/app/(dashboard)/templates/new/page.tsx",
     "does": "An editor per channel: an SMS segment meter, an RCS card composer with suggestions, a WhatsApp composer, and email and voice previews. A new template waits for operator approval.",
     "actions": [
      "Save",
      "Upload media",
      "Register with carrier"
     ],
     "starts": "Save calls POST /v1/templates, which writes a pending row to Postgres templates.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/templates",
       "op": "CreateTemplate",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/templates/{id}/carrier-registration",
       "op": "RegisterTemplateWithCarrier",
       "impl": true,
       "file": "internal/api/rcs_template_registration.go",
       "stores": [
        "Postgres templates",
        "Postgres rcs_agent_carrier_launches",
        "Carrier RCS vendor API"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/media",
       "op": "UploadMedia",
       "impl": true,
       "file": "internal/api/media.go",
       "stores": [
        "Postgres media_assets",
        "Disk media store"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/links/config",
       "op": "GetLinkConfig",
       "impl": "mounted",
       "file": "internal/api/links.go",
       "stores": [
        "Postgres link_domains"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/rcs/agents",
       "op": "ListRcsAgents",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/registrations",
       "op": "ListRegistrations",
       "impl": true,
       "file": "internal/api/registrations.go",
       "stores": [
        "Postgres registrations"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Developer",
   "items": [
    {
     "key": "tenant-api-keys",
     "label": "API keys",
     "route": "/developer/api-keys",
     "page": "src/app/(dashboard)/developer/api-keys/page.tsx",
     "does": "Keys for the public API, each with scopes, plus an IP allowlist and the current rate limit. The secret is shown once; the backend keeps only its hash.",
     "actions": [
      "Create key",
      "Rotate",
      "Revoke",
      "IP allowlist"
     ],
     "starts": "Loads with GET /v1/developer/api-keys from Postgres api_keys (/developer redirects here).",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/developer/api-keys",
       "op": "ListApiKeys",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres api_keys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/developer/api-keys",
       "op": "CreateApiKey",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres api_keys"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/developer/api-keys/{id}/rotate",
       "op": "RotateApiKey",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres api_keys"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/developer/api-keys/{id}",
       "op": "RevokeApiKey",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres api_keys"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/developer/scopes",
       "op": "ListApiScopes",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/developer/ip-allowlist",
       "op": "ListIpAllowlist",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres ip_allowlist"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/developer/ip-allowlist",
       "op": "AddIpAllowlistEntry",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres ip_allowlist"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/developer/ip-allowlist/{id}",
       "op": "RemoveIpAllowlistEntry",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres ip_allowlist"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/developer/rate-limit",
       "op": "GetRateLimit",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres tenants"
       ]
      }
     ]
    },
    {
     "key": "tenant-webhooks",
     "label": "Webhooks",
     "route": "/developer/webhooks",
     "page": "src/app/(dashboard)/developer/webhooks/page.tsx",
     "does": "Endpoints the backend calls with signed events such as message.delivered and message.failed.",
     "actions": [
      "Add endpoint",
      "Signing secret",
      "Delete"
     ],
     "starts": "Loads with GET /v1/developer/webhooks from Postgres webhook_endpoints.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/developer/webhooks",
       "op": "ListWebhookEndpoints",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/developer/webhooks",
       "op": "CreateWebhookEndpoint",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/developer/webhooks/{id}",
       "op": "UpdateWebhookEndpoint",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/developer/webhooks/{id}",
       "op": "DeleteWebhookEndpoint",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      }
     ]
    },
    {
     "key": "tenant-webhook",
     "label": "Webhook detail",
     "route": "/developer/webhooks/[id]",
     "page": "src/app/(dashboard)/developer/webhooks/[id]/page.tsx",
     "does": "One endpoint's delivery log, with resend and a test event, and an optional vendor format (WebEngage, MoEngage, CleverTap).",
     "actions": [
      "Resend",
      "Send test event",
      "Vendor format"
     ],
     "starts": "Loads with GET /v1/developer/webhooks/{id} and its events from Postgres webhook_events.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/developer/webhooks/{id}",
       "op": "GetWebhookEndpoint",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/developer/webhooks/{id}/events",
       "op": "ListWebhookEvents",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/developer/webhooks/{id}/events/{eventId}/resend",
       "op": "ResendWebhookEvent",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/developer/webhooks/{id}/test-event",
       "op": "SendWebhookTestEvent",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_events"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/developer/webhooks/{id}/integration",
       "op": "GetWebhookIntegration",
       "impl": "mounted",
       "file": "internal/api/webhook_integrations.go",
       "stores": [
        "Postgres webhook_integrations"
       ]
      },
      {
       "m": "PUT",
       "p": "/v1/developer/webhooks/{id}/integration",
       "op": "PutWebhookIntegration",
       "impl": "mounted",
       "file": "internal/api/webhook_integrations.go",
       "stores": [
        "Postgres webhook_integrations"
       ]
      }
     ]
    },
    {
     "key": "tenant-logs",
     "label": "Message logs",
     "route": "/developer/logs",
     "page": "src/app/(dashboard)/developer/logs/page.tsx",
     "does": "Every message the tenant sent, from the API or a campaign, with filters.",
     "actions": [
      "Filters"
     ],
     "starts": "Loads with GET /v1/messages from ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/messages",
       "op": "ListMessages",
       "impl": true,
       "file": "internal/api/messages.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse email_events"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}",
       "op": "GetCampaign",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/automation/journeys/{id}",
       "op": "GetJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys",
        "Postgres journey_enrollments"
       ]
      }
     ]
    },
    {
     "key": "tenant-log",
     "label": "Message detail",
     "route": "/developer/logs/[id]",
     "page": "src/app/(dashboard)/developer/logs/[id]/page.tsx",
     "does": "One message: its current state (queued, sent, delivered, undelivered, expired), the carrier's answer and the charge.",
     "actions": [],
     "starts": "Loads with GET /v1/messages/{id}, the newest version of the row in ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/messages/{id}",
       "op": "GetMessage",
       "impl": true,
       "file": "internal/api/messages.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse email_events"
       ]
      }
     ]
    },
    {
     "key": "tenant-verify",
     "label": "Verify services",
     "route": "/developer/verify",
     "page": "src/app/(dashboard)/developer/verify/page.tsx",
     "does": "One-time-code (OTP) services the customer calls from their own app.",
     "actions": [
      "New service"
     ],
     "starts": "Loads with GET /v1/verify/services from Postgres verify_services.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/verify/services",
       "op": "ListVerifyServices",
       "impl": true,
       "file": "internal/api/verify.go",
       "stores": [
        "Postgres verify_services"
       ]
      }
     ]
    },
    {
     "key": "tenant-verify-new",
     "label": "New verify service",
     "route": "/developer/verify/new",
     "page": "src/app/(dashboard)/developer/verify/new/page.tsx",
     "does": "Set up a service: name, channels, code length and lifetime, rate limits and allowed regions.",
     "actions": [
      "Create"
     ],
     "starts": "Calls POST /v1/verify/services, which writes Postgres verify_services.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/verify/services",
       "op": "CreateVerifyService",
       "impl": true,
       "file": "internal/api/verify.go",
       "stores": [
        "Postgres verify_services"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      }
     ]
    },
    {
     "key": "tenant-verify-service",
     "label": "Verify service",
     "route": "/developer/verify/[id]",
     "page": "src/app/(dashboard)/developer/verify/[id]/page.tsx",
     "does": "Edit the service and try it: send a code to a number and check it. Sending a code goes through the normal send path.",
     "actions": [
      "Save",
      "Try it"
     ],
     "starts": "Loads with GET /v1/verify/services/{id}; Try it calls POST /v1/verify/services/{id}/verifications.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/verify/services/{id}",
       "op": "GetVerifyService",
       "impl": true,
       "file": "internal/api/verify.go",
       "stores": [
        "Postgres verify_services"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/verify/services/{id}",
       "op": "UpdateVerifyService",
       "impl": true,
       "file": "internal/api/verify.go",
       "stores": [
        "Postgres verify_services"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/verify/services/{id}/verifications",
       "op": "CreateVerification",
       "impl": true,
       "file": "internal/api/verify.go",
       "stores": [
        "Postgres verifications",
        "ClickHouse messages",
        "Carrier SMPP bind"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/verify/services/{id}/verifications/{vid}/check",
       "op": "CheckVerification",
       "impl": true,
       "file": "internal/api/verify.go",
       "stores": [
        "Postgres verifications"
       ]
      }
     ]
    },
    {
     "key": "tenant-verify-analytics",
     "label": "Verify analytics",
     "route": "/developer/verify/[id]/analytics",
     "page": "src/app/(dashboard)/developer/verify/[id]/analytics/page.tsx",
     "does": "Success rate over time and fraud signals for one service.",
     "actions": [
      "Trend",
      "Attempts"
     ],
     "starts": "Loads with GET /v1/verify/services/{id}/analytics from Postgres verifications.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/verify/services/{id}/analytics",
       "op": "GetVerifyAnalytics",
       "impl": true,
       "file": "internal/api/verify.go",
       "stores": [
        "Postgres verifications"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/verify/services/{id}/attempts",
       "op": "ListVerificationAttempts",
       "impl": true,
       "file": "internal/api/verify.go",
       "stores": [
        "Postgres verifications"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Analytics",
   "items": [
    {
     "key": "tenant-analytics",
     "label": "Analytics",
     "route": "/analytics",
     "page": "src/app/(dashboard)/analytics/page.tsx",
     "does": "Delivery rate over time, deliverability by country and channel, unusual traffic and a per-campaign comparison. Reports can be scheduled by email or exported to an S3 bucket.",
     "actions": [
      "Scheduled reports",
      "Export to S3",
      "Compare campaigns"
     ],
     "starts": "Loads with GET /v1/analytics from ClickHouse messages and message_rollup_hourly.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/analytics",
       "op": "GetAnalytics",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse message_rollup_hourly"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/analytics/reports",
       "op": "ListScheduledReports",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "Postgres scheduled_reports"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/analytics/reports",
       "op": "CreateScheduledReport",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "Postgres scheduled_reports"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/analytics/reports/{id}",
       "op": "UpdateScheduledReport",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "Postgres scheduled_reports"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/analytics/reports/{id}",
       "op": "DeleteScheduledReport",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "Postgres scheduled_reports"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/report-export/s3",
       "op": "GetReportS3",
       "impl": "mounted",
       "file": "internal/api/report_s3.go",
       "stores": [
        "Postgres report_s3_destinations"
       ]
      },
      {
       "m": "PUT",
       "p": "/v1/report-export/s3",
       "op": "PutReportS3",
       "impl": "mounted",
       "file": "internal/api/report_s3.go",
       "stores": [
        "Postgres report_s3_destinations"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/report-export/s3",
       "op": "DeleteReportS3",
       "impl": "mounted",
       "file": "internal/api/report_s3.go",
       "stores": [
        "Postgres report_s3_destinations"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/report-export/s3/test",
       "op": "TestReportS3",
       "impl": "mounted",
       "file": "internal/api/report_s3.go",
       "stores": [
        "Postgres report_s3_destinations"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns",
       "op": "ListCampaigns",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      }
     ]
    },
    {
     "key": "tenant-analytics-errors",
     "label": "Errors",
     "route": "/analytics/errors",
     "page": "src/app/(dashboard)/analytics/errors/page.tsx",
     "does": "Why messages failed, grouped by the explained failure reason.",
     "actions": [
      "Filter by campaign"
     ],
     "starts": "Loads with GET /v1/analytics/errors from ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/analytics/errors",
       "op": "GetErrorBreakdown",
       "impl": "mounted",
       "file": "internal/api/analytics_detail.go",
       "stores": [
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns",
       "op": "ListCampaigns",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      }
     ]
    },
    {
     "key": "tenant-analytics-latency",
     "label": "Latency",
     "route": "/analytics/latency",
     "page": "src/app/(dashboard)/analytics/latency/page.tsx",
     "does": "How long delivery takes per channel, from send to handset receipt.",
     "actions": [
      "By channel"
     ],
     "starts": "Loads with GET /v1/analytics/latency from ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/analytics/latency",
       "op": "GetLatencyStats",
       "impl": "mounted",
       "file": "internal/api/analytics_detail.go",
       "stores": [
        "ClickHouse messages"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Billing",
   "items": [
    {
     "key": "tenant-billing",
     "label": "Billing overview",
     "route": "/billing",
     "page": "src/app/(dashboard)/billing/page.tsx",
     "does": "Owner only. Wallet balances, the ledger of every charge and refund, and saved cards. A message is charged when it is delivered and refunded otherwise; there is no self top-up, credit is added by an operator.",
     "actions": [
      "Add card",
      "Remove card",
      "Set default"
     ],
     "starts": "Loads with GET /v1/wallet/balances and GET /v1/wallet/ledger from Postgres.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/wallet/balances",
       "op": "ListWalletBalances",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres wallet_balances"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/wallet/ledger",
       "op": "ListLedger",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres wallet_ledger"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/wallet/payment-methods",
       "op": "ListPaymentMethods",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres payment_methods"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/wallet/payment-methods",
       "op": "AddPaymentMethod",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres payment_methods"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/wallet/payment-methods/{id}",
       "op": "RemovePaymentMethod",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres payment_methods"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/wallet/payment-methods/{id}/default",
       "op": "SetDefaultPaymentMethod",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres payment_methods"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/billing/invoices",
       "op": "ListInvoices",
       "impl": true,
       "file": "internal/api/billing.go",
       "stores": [
        "Postgres invoices"
       ]
      }
     ]
    },
    {
     "key": "tenant-account-invoices",
     "label": "Invoices",
     "route": "/billing/account-invoices",
     "page": "src/app/(dashboard)/billing/account-invoices/page.tsx",
     "does": "Postpaid account invoices, with a filter and export.",
     "actions": [
      "Filter",
      "Export"
     ],
     "starts": "Loads with GET /v1/billing/account-invoices from Postgres account_invoices.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/billing/account-invoices",
       "op": "ListAccountInvoices",
       "impl": true,
       "file": "internal/api/postpaid.go",
       "stores": [
        "Postgres account_invoices"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/billing/account-invoices/export",
       "op": "ExportAccountInvoices",
       "impl": true,
       "file": "internal/api/postpaid.go",
       "stores": [
        "Postgres account_invoices"
       ]
      }
     ]
    },
    {
     "key": "tenant-statements",
     "label": "Statements",
     "route": "/billing/invoices",
     "page": "src/app/(dashboard)/billing/invoices/page.tsx",
     "does": "Usage statements by period.",
     "actions": [],
     "starts": "Loads with GET /v1/billing/invoices from Postgres invoices.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/billing/invoices",
       "op": "ListInvoices",
       "impl": true,
       "file": "internal/api/billing.go",
       "stores": [
        "Postgres invoices"
       ]
      }
     ]
    },
    {
     "key": "tenant-statement",
     "label": "Statement detail",
     "route": "/billing/invoices/[id]",
     "page": "src/app/(dashboard)/billing/invoices/[id]/page.tsx",
     "does": "The lines of one statement.",
     "actions": [],
     "starts": "Loads with GET /v1/billing/invoices/{id} from Postgres invoices and invoice_line_items.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/billing/invoices/{id}",
       "op": "GetInvoice",
       "impl": true,
       "file": "internal/api/billing.go",
       "stores": [
        "Postgres invoices",
        "Postgres invoice_line_items"
       ]
      }
     ]
    },
    {
     "key": "tenant-usage",
     "label": "Usage",
     "route": "/billing/usage",
     "page": "src/app/(dashboard)/billing/usage/page.tsx",
     "does": "Spend by channel, campaign and journey.",
     "actions": [],
     "starts": "Loads with GET /v1/billing/usage from ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/billing/usage",
       "op": "GetUsage",
       "impl": true,
       "file": "internal/api/billing.go",
       "stores": [
        "ClickHouse messages"
       ]
      }
     ]
    },
    {
     "key": "tenant-prices",
     "label": "My prices",
     "route": "/billing/prices",
     "page": "src/app/(dashboard)/billing/prices/page.tsx",
     "does": "What each message costs this tenant per channel and country. WhatsApp Meta charges are not built in the backend yet.",
     "actions": [],
     "starts": "Loads with GET /v1/pricing from Postgres pricing_rates and rate_overrides.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/pricing",
       "op": "ListPricing",
       "impl": true,
       "file": "internal/api/pricing.go",
       "stores": [
        "Postgres pricing_rates",
        "Postgres rate_overrides"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/capabilities",
       "op": "GetCapabilities",
       "impl": true,
       "file": "internal/api/channels.go",
       "stores": [
        "Postgres tenant_channels",
        "Postgres sender_ids"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/pricing/whatsapp-meta",
       "op": "GetWhatsAppMetaRates",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-estimator",
     "label": "Estimator",
     "route": "/billing/estimator",
     "page": "src/app/(dashboard)/billing/estimator/page.tsx",
     "does": "A what-if calculator: volume, channel and country in, cost out.",
     "actions": [
      "Estimate"
     ],
     "starts": "Calls POST /v1/billing/estimate against Postgres pricing_rates.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/billing/estimate",
       "op": "EstimateCost",
       "impl": true,
       "file": "internal/api/pricing.go",
       "stores": [
        "Postgres pricing_rates",
        "Postgres rate_overrides"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Settings",
   "items": [
    {
     "key": "tenant-settings",
     "label": "Settings",
     "route": "/settings",
     "page": "src/app/(dashboard)/settings/page.tsx",
     "does": "A directory of the settings pages for owners and admins. If an operator has blocked Settings, the sidebar shows Profile, Team and Security instead.",
     "actions": [],
     "starts": "Makes no backend calls of its own.",
     "ops": []
    },
    {
     "key": "tenant-profile",
     "label": "Profile",
     "route": "/settings/profile",
     "page": "src/app/(dashboard)/settings/profile/page.tsx",
     "does": "Your name, the company name and your password.",
     "actions": [
      "Save",
      "Change password"
     ],
     "starts": "Save calls PATCH /v1/me (Postgres users) and PATCH /v1/tenant (Postgres tenants).",
     "ops": [
      {
       "m": "PATCH",
       "p": "/v1/me",
       "op": "UpdateMe",
       "impl": true,
       "file": "internal/api/me.go",
       "stores": [
        "Postgres users"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/tenant",
       "op": "UpdateTenant",
       "impl": true,
       "file": "internal/api/me.go",
       "stores": [
        "Postgres tenants"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/auth/password",
       "op": "ChangePassword",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres users"
       ]
      }
     ]
    },
    {
     "key": "tenant-security",
     "label": "Security",
     "route": "/settings/security",
     "page": "src/app/(dashboard)/settings/security/page.tsx",
     "does": "Two-step sign-in (enroll, confirm, recovery codes, turn off), single sign-on and active sessions.",
     "actions": [
      "Turn on two-step",
      "Recovery codes",
      "SSO",
      "Revoke session"
     ],
     "starts": "Loads with GET /v1/sessions and GET /v1/sso from Postgres.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/auth/mfa/enroll",
       "op": "EnrollMfa",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres users"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/auth/mfa/enroll/confirm",
       "op": "ConfirmMfaEnrollment",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres users",
        "Postgres mfa_recovery_codes"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/auth/mfa/disable",
       "op": "DisableMfa",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres users",
        "Postgres mfa_recovery_codes"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sso",
       "op": "GetSso",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "Postgres tenant_settings"
       ]
      },
      {
       "m": "PUT",
       "p": "/v1/sso",
       "op": "UpdateSso",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "Postgres tenant_settings"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sessions",
       "op": "ListSessions",
       "impl": true,
       "file": "internal/api/auth.go",
       "stores": [
        "Postgres sessions"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/sessions/{id}",
       "op": "RevokeSession",
       "impl": true,
       "file": "internal/api/auth.go",
       "stores": [
        "Postgres sessions"
       ]
      }
     ]
    },
    {
     "key": "tenant-alerts",
     "label": "Alerts",
     "route": "/settings/alerts",
     "page": "src/app/(dashboard)/settings/alerts/page.tsx",
     "does": "Thresholds that raise a banner: low balance, delivery rate, spend and volume.",
     "actions": [
      "Save thresholds"
     ],
     "starts": "Loads with GET /v1/alerts from Postgres alert_rules.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/alerts",
       "op": "GetAlerts",
       "impl": true,
       "file": "internal/api/alerts.go",
       "stores": [
        "Postgres alert_rules"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/alerts",
       "op": "UpdateAlerts",
       "impl": true,
       "file": "internal/api/alerts.go",
       "stores": [
        "Postgres alert_rules"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/wallet/balances",
       "op": "ListWalletBalances",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres wallet_balances"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/analytics",
       "op": "GetAnalytics",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse message_rollup_hourly"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/billing/usage",
       "op": "GetUsage",
       "impl": true,
       "file": "internal/api/billing.go",
       "stores": [
        "ClickHouse messages"
       ]
      }
     ]
    },
    {
     "key": "tenant-limits",
     "label": "Limits",
     "route": "/settings/limits",
     "page": "src/app/(dashboard)/settings/limits/page.tsx",
     "does": "Frequency caps per channel: how many messages one person may get in a window. The send path checks the cap in Redis after the send gate.",
     "actions": [
      "Set cap",
      "Remove limits"
     ],
     "starts": "Loads with GET /v1/frequency-caps from Postgres frequency_caps.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/frequency-caps",
       "op": "ListFrequencyCaps",
       "impl": "mounted",
       "file": "internal/api/frequency_caps.go",
       "stores": [
        "Postgres frequency_caps"
       ]
      },
      {
       "m": "PUT",
       "p": "/v1/frequency-caps/{channel}",
       "op": "PutFrequencyCap",
       "impl": "mounted",
       "file": "internal/api/frequency_caps.go",
       "stores": [
        "Postgres frequency_caps"
       ]
      }
     ]
    },
    {
     "key": "tenant-branding",
     "label": "Branding",
     "route": "/settings/branding",
     "page": "src/app/(dashboard)/settings/branding/page.tsx",
     "does": "White-label the dashboard: name, logo, colours and a custom sign-in domain checked through DNS.",
     "actions": [
      "Save",
      "Upload logo",
      "Verify domain",
      "Remove branding"
     ],
     "starts": "Loads with GET /v1/branding from Postgres tenant_branding.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/branding",
       "op": "GetBranding",
       "impl": "mounted",
       "file": "internal/api/branding.go",
       "stores": [
        "Postgres tenant_branding"
       ]
      },
      {
       "m": "PUT",
       "p": "/v1/branding",
       "op": "PutBranding",
       "impl": "mounted",
       "file": "internal/api/branding.go",
       "stores": [
        "Postgres tenant_branding"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/branding",
       "op": "DeleteBranding",
       "impl": "mounted",
       "file": "internal/api/branding.go",
       "stores": [
        "Postgres tenant_branding"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/branding/verify-domain",
       "op": "VerifyBrandingDomain",
       "impl": "mounted",
       "file": "internal/api/branding.go",
       "stores": [
        "Postgres tenant_branding"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/media",
       "op": "UploadMedia",
       "impl": true,
       "file": "internal/api/media.go",
       "stores": [
        "Postgres media_assets",
        "Disk media store"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/branding/applied",
       "op": "GetAppliedBranding",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-link-domains",
     "label": "Link domains",
     "route": "/settings/link-domains",
     "page": "src/app/(dashboard)/settings/link-domains/page.tsx",
     "does": "The tenant's own short-link domain, used in tracked links instead of the shared one.",
     "actions": [
      "Add",
      "Validate",
      "Delete"
     ],
     "starts": "Loads with GET /v1/links/domains from Postgres link_domains.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/links/domains",
       "op": "ListLinkDomains",
       "impl": true,
       "file": "internal/api/link_domains.go",
       "stores": [
        "Postgres link_domains"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/links/domains",
       "op": "CreateLinkDomain",
       "impl": true,
       "file": "internal/api/link_domains.go",
       "stores": [
        "Postgres link_domains"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/links/domains/{id}",
       "op": "GetLinkDomain",
       "impl": true,
       "file": "internal/api/link_domains.go",
       "stores": [
        "Postgres link_domains"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/links/domains/{id}/validate",
       "op": "ValidateLinkDomain",
       "impl": true,
       "file": "internal/api/link_domains.go",
       "stores": [
        "Postgres link_domains"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/links/domains/{id}",
       "op": "DeleteLinkDomain",
       "impl": true,
       "file": "internal/api/link_domains.go",
       "stores": [
        "Postgres link_domains"
       ]
      }
     ]
    },
    {
     "key": "tenant-consent-forms",
     "label": "Consent forms",
     "route": "/settings/consent-forms",
     "page": "src/app/(dashboard)/settings/consent-forms/page.tsx",
     "does": "Public opt-in forms with their own links. The page exists but the backend has no consent-form routes yet.",
     "actions": [
      "New form",
      "Edit",
      "Delete"
     ],
     "starts": "Would start with GET /v1/consent-forms; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/consent-forms",
       "op": "ListConsentForms",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/consent-forms",
       "op": "CreateConsentForm",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PATCH",
       "p": "/v1/consent-forms/{id}",
       "op": "UpdateConsentForm",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "DELETE",
       "p": "/v1/consent-forms/{id}",
       "op": "DeleteConsentForm",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-data",
     "label": "Data",
     "route": "/settings/data",
     "page": "src/app/(dashboard)/settings/data/page.tsx",
     "does": "How long message logs are kept, and where the data lives.",
     "actions": [
      "Save retention"
     ],
     "starts": "Loads with GET /v1/data-retention from Postgres tenant_settings.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/data-retention",
       "op": "GetDataRetention",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "Postgres tenant_settings"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/data-retention",
       "op": "UpdateDataRetention",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "Postgres tenant_settings"
       ]
      }
     ]
    },
    {
     "key": "tenant-team",
     "label": "Team",
     "route": "/settings/team",
     "page": "src/app/(dashboard)/settings/team/page.tsx",
     "does": "Invite people and set their role (owner, admin, member, viewer). Resetting a member's two-step sign-in is not built in the backend yet.",
     "actions": [
      "Invite",
      "Change role",
      "Remove",
      "Reset two-step"
     ],
     "starts": "Loads with GET /v1/team from Postgres tenant_users and users.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/team",
       "op": "GetTeamMembers",
       "impl": true,
       "file": "internal/api/team.go",
       "stores": [
        "Postgres tenant_users",
        "Postgres users"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/team/invite",
       "op": "InviteTeamMember",
       "impl": true,
       "file": "internal/api/team.go",
       "stores": [
        "Postgres tenant_users",
        "Postgres users"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/team/{id}",
       "op": "UpdateTeamMemberRole",
       "impl": true,
       "file": "internal/api/team.go",
       "stores": [
        "Postgres tenant_users",
        "Redis role cache"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/team/{id}",
       "op": "RemoveTeamMember",
       "impl": true,
       "file": "internal/api/team.go",
       "stores": [
        "Postgres tenant_users"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/team/{id}/mfa/reset",
       "op": "ResetTeamMemberMfa",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Guide",
   "items": [
    {
     "key": "tenant-guide",
     "label": "Guide",
     "route": "/guide",
     "page": "src/app/(dashboard)/guide/page.tsx",
     "does": "A setup checklist (password, documents, email, two-step sign-in) and the \"Send your first message\" steps: register a sender, create a template, add contacts, send a campaign. Each step ticks itself from what the account already has.",
     "actions": [
      "Resend verification email",
      "Setup checklist",
      "First message steps"
     ],
     "starts": "Reads GET /v1/me and GET /v1/capabilities, then the sender, template, contact and campaign lists to tick the steps.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/me",
       "op": "GetMe",
       "impl": true,
       "file": "internal/api/me.go",
       "stores": [
        "Postgres sessions",
        "Postgres users"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/capabilities",
       "op": "GetCapabilities",
       "impl": true,
       "file": "internal/api/channels.go",
       "stores": [
        "Postgres tenant_channels",
        "Postgres sender_ids"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contacts",
       "op": "ListContacts",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contacts",
        "Postgres contact_list_members",
        "Postgres number_lookups"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns",
       "op": "ListCampaigns",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/auth/verify-email/resend",
       "op": "ResendVerificationEmail",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres email_verifications",
        "Redis resend limit"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Support",
   "items": [
    {
     "key": "tenant-support",
     "label": "Tickets",
     "route": "/support",
     "page": "src/app/(dashboard)/support/page.tsx",
     "does": "Support tickets the tenant has opened with the platform team.",
     "actions": [
      "New ticket"
     ],
     "starts": "Loads with GET /v1/support/tickets from Postgres support_tickets.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/support/tickets",
       "op": "GetSupportTickets",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres support_tickets"
       ]
      }
     ]
    },
    {
     "key": "tenant-support-new",
     "label": "New ticket",
     "route": "/support/new",
     "page": "src/app/(dashboard)/support/new/page.tsx",
     "does": "Open a ticket; it lands in the operator support queue.",
     "actions": [
      "Submit"
     ],
     "starts": "Calls POST /v1/support/tickets, which writes Postgres support_tickets and support_messages.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/support/tickets",
       "op": "CreateSupportTicket",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres support_tickets",
        "Postgres support_messages"
       ]
      }
     ]
    },
    {
     "key": "tenant-support-ticket",
     "label": "Ticket",
     "route": "/support/[id]",
     "page": "src/app/(dashboard)/support/[id]/page.tsx",
     "does": "The thread of one ticket, with a reply box.",
     "actions": [
      "Reply"
     ],
     "starts": "Loads with GET /v1/support/tickets/{id}.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/support/tickets/{id}",
       "op": "GetSupportTicket",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres support_tickets",
        "Postgres support_messages"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/support/tickets/{id}/messages",
       "op": "AddSupportMessage",
       "impl": true,
       "file": "internal/api/support.go",
       "stores": [
        "Postgres support_messages"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Sign-in and gates",
   "items": [
    {
     "key": "tenant-login",
     "label": "Sign in",
     "route": "/login",
     "page": "src/app/(auth)/login/page.tsx",
     "does": "Email and password sign-in, branded by the host name for white-label tenants. Redis limits failed attempts; with two-step on, the backend answers with a challenge instead of a session.",
     "actions": [
      "Sign in",
      "Forgot password",
      "Sign up"
     ],
     "starts": "Calls POST /v1/auth/login, which checks Postgres users, writes sessions or mfa_challenges, and counts attempts in Redis.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/auth/login",
       "op": "Login",
       "impl": true,
       "file": "internal/api/auth.go",
       "stores": [
        "Postgres users",
        "Postgres sessions",
        "Postgres mfa_challenges",
        "Redis login limit"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/branding/public",
       "op": "GetPublicBranding",
       "impl": "mounted",
       "file": "internal/api/branding.go",
       "stores": [
        "Postgres tenant_branding"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/branding/platform",
       "op": "GetPlatformBranding",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-login-mfa",
     "label": "Two-step code",
     "route": "/login/mfa",
     "page": "src/app/(auth)/login/mfa/page.tsx",
     "does": "Enter the authenticator code (or a recovery code) to finish signing in.",
     "actions": [
      "Verify"
     ],
     "starts": "Calls POST /v1/auth/mfa/challenge, which closes the challenge and writes a session.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/auth/mfa/challenge",
       "op": "VerifyMfaChallenge",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres mfa_challenges",
        "Postgres sessions"
       ]
      }
     ]
    },
    {
     "key": "tenant-signup",
     "label": "Sign up",
     "route": "/signup",
     "page": "src/app/(auth)/signup/page.tsx",
     "does": "Create an account: full name, email, password, organisation and country. The backend creates the tenant and its owner in one database function and emails a verification link.",
     "actions": [
      "Create account"
     ],
     "starts": "Calls POST /v1/auth/signup, which writes Postgres users, tenants and email_verifications; Redis limits sign-ups.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/auth/signup",
       "op": "Signup",
       "impl": true,
       "file": "internal/api/auth.go",
       "stores": [
        "Postgres users",
        "Postgres tenants",
        "Postgres email_verifications",
        "Redis signup limit"
       ]
      }
     ]
    },
    {
     "key": "tenant-forgot",
     "label": "Forgot password",
     "route": "/forgot",
     "page": "src/app/(auth)/forgot/page.tsx",
     "does": "Ask for a password-reset email.",
     "actions": [
      "Send reset link"
     ],
     "starts": "Calls POST /v1/auth/password/forgot, which writes Postgres password_resets.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/auth/password/forgot",
       "op": "RequestPasswordReset",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres password_resets"
       ]
      }
     ]
    },
    {
     "key": "tenant-reset-password",
     "label": "Reset password",
     "route": "/reset-password",
     "page": "src/app/(auth-neutral)/reset-password/page.tsx",
     "does": "Set a new password from the emailed link.",
     "actions": [
      "Save password"
     ],
     "starts": "Calls POST /v1/auth/password/reset.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/auth/password/reset",
       "op": "ResetPassword",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres password_resets",
        "Postgres users"
       ]
      }
     ]
    },
    {
     "key": "tenant-verify-email",
     "label": "Verify email",
     "route": "/verify-email",
     "page": "src/app/(auth-neutral)/verify-email/page.tsx",
     "does": "The landing page of the email-verification link.",
     "actions": [],
     "starts": "Calls POST /v1/auth/verify-email/confirm, which marks the user verified in Postgres.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/auth/verify-email/confirm",
       "op": "ConfirmVerificationEmail",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres email_verifications",
        "Postgres users"
       ]
      }
     ]
    },
    {
     "key": "tenant-accept",
     "label": "Accept documents",
     "route": "/accept",
     "page": "src/app/accept/page.tsx",
     "does": "Owners and admins must accept the compliance documents before using the dashboard. Both document routes are missing in the backend, so this gate cannot be passed today.",
     "actions": [
      "Accept",
      "Sign out"
     ],
     "starts": "Would start with GET /v1/compliance/documents; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/compliance/documents",
       "op": "ListComplianceDocuments",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/compliance/acceptances",
       "op": "AcceptComplianceDocument",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "tenant-change-password",
     "label": "Change password",
     "route": "/change-password",
     "page": "src/app/change-password/page.tsx",
     "does": "Shown when the backend answers 403 password_change_required, for example after a temporary password.",
     "actions": [
      "Save password",
      "Sign out"
     ],
     "starts": "Calls PATCH /v1/auth/password, which updates Postgres users.",
     "ops": [
      {
       "m": "PATCH",
       "p": "/v1/auth/password",
       "op": "ChangePassword",
       "impl": true,
       "file": "internal/api/account.go",
       "stores": [
        "Postgres users"
       ]
      }
     ]
    },
    {
     "key": "tenant-deactivated",
     "label": "Deactivated",
     "route": "/deactivated",
     "page": "src/app/deactivated/page.tsx",
     "does": "Shown when the account has been deactivated. It only offers Sign out.",
     "actions": [
      "Sign out"
     ],
     "starts": "Makes no backend calls of its own.",
     "ops": []
    },
    {
     "key": "tenant-restricted",
     "label": "Restricted",
     "route": "/restricted",
     "page": "src/app/(dashboard)/restricted/page.tsx",
     "does": "Shown when your role or a per-tenant grant blocks the area you opened.",
     "actions": [],
     "starts": "Makes no backend calls of its own; the decision comes from GET /v1/me.",
     "ops": []
    }
   ]
  }
 ],
 "operator": [
  {
   "group": "Console",
   "items": [
    {
     "key": "op-shell",
     "label": "Console frame",
     "route": "/admin/*",
     "page": "src/app/(admin)/layout.tsx",
     "does": "The frame around every operator page. It checks the operator session, sends you to sign in or to change a temporary password, shows a fallback alert when traffic is on a backup route, and keeps a live event stream open. Admin-only actions (impersonate, suspend, throttle, credit, payments, rates) are enforced by the backend, not hidden in the menu.",
     "actions": [
      "Sign out",
      "Fallback alert"
     ],
     "starts": "Each page load calls GET /v1/operator/me from Postgres operator_users; the event stream is GET /v1/operator/events through the /api/operator/events proxy.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/me",
       "op": "GetOperatorMe",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres operator_users"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/events",
       "op": "streamOperatorEvents",
       "impl": "mounted",
       "file": "internal/api/events.go",
       "stores": [
        "Redis operator events channel"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/route-fallbacks",
       "op": "GetRouteFallbacks",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Tenants",
   "items": [
    {
     "key": "op-tenants",
     "label": "Tenants",
     "route": "/admin/tenants",
     "page": "src/app/(admin)/admin/tenants/page.tsx",
     "does": "Every customer account with status, labels and filters. Creating a tenant from here is not built in the backend yet; accounts come from self sign-up.",
     "actions": [
      "Filter",
      "Create tenant"
     ],
     "starts": "Loads with GET /v1/operator/tenants from Postgres tenants, read through the operator pool.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/tenants",
       "op": "GetTenants",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/labels",
       "op": "GetTenantLabels",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants",
       "op": "CreateTenant",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "op-tenant",
     "label": "Tenant overview",
     "route": "/admin/tenants/[id]",
     "page": "src/app/(admin)/admin/tenants/[id]/page.tsx",
     "does": "Everything about one tenant and the levers on it: suspend, reinstate, throttle, flag for abuse, channels on and off, email pause, wallet credit, postpaid payments and credit limit, invoices, and support access (impersonation). Every change is written to the operator audit log. Hold, deactivate, edit, labels, owner sign-in help, lifting a STOP and deletion are not built in the backend yet.",
     "actions": [
      "Suspend",
      "Reinstate",
      "Throttle",
      "Flag abuse",
      "Channels",
      "Email pause",
      "Issue credit",
      "Record payment",
      "Credit limit",
      "Support access",
      "Delete tenant"
     ],
     "starts": "Loads with GET /v1/operator/tenants/{id} (Postgres tenants and tenant_channels, ClickHouse rollups) and GET /v1/operator/tenants/{id}/wallet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}",
       "op": "GetTenantDetail",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres tenant_channels",
        "ClickHouse message_rollup_hourly"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/wallet",
       "op": "GetTenantWallet",
       "impl": true,
       "file": "internal/api/operator_wallet_credit.go",
       "stores": [
        "Postgres wallet_balances",
        "Postgres wallet_ledger"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/wallet/credit",
       "op": "CreditTenantWallet",
       "impl": true,
       "file": "internal/api/postpaid.go",
       "stores": [
        "Postgres wallet_balances",
        "Postgres wallet_ledger",
        "Postgres account_invoices"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/suspend",
       "op": "SuspendTenant",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/reinstate",
       "op": "ReinstateTenant",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/throttle",
       "op": "ThrottleTenant",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/flag-abuse",
       "op": "FlagTenantForAbuse",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/dismiss-flag",
       "op": "DismissFlag",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/operator/tenants/{id}/channels/{channel}",
       "op": "SetTenantChannel",
       "impl": "mounted",
       "file": "internal/api/channels.go",
       "stores": [
        "Postgres tenant_channels"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/email",
       "op": "GetOperatorTenantEmail",
       "impl": true,
       "file": "internal/api/email.go",
       "stores": [
        "Postgres tenants",
        "ClickHouse email_events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/email/pause",
       "op": "PauseTenantEmail",
       "impl": true,
       "file": "internal/api/email.go",
       "stores": [
        "Postgres tenants"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/email/resume",
       "op": "ResumeTenantEmail",
       "impl": true,
       "file": "internal/api/email.go",
       "stores": [
        "Postgres tenants"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/invoices",
       "op": "ListTenantInvoices",
       "impl": true,
       "file": "internal/api/postpaid.go",
       "stores": [
        "Postgres account_invoices"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/invoices/export",
       "op": "ExportTenantInvoices",
       "impl": true,
       "file": "internal/api/postpaid.go",
       "stores": [
        "Postgres account_invoices"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/payments",
       "op": "ListTenantPayments",
       "impl": true,
       "file": "internal/api/postpaid.go",
       "stores": [
        "Postgres tenant_payments"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/payments",
       "op": "RecordTenantPayment",
       "impl": true,
       "file": "internal/api/postpaid.go",
       "stores": [
        "Postgres tenant_payments",
        "Postgres wallet_ledger"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/payments/{paymentId}/void",
       "op": "VoidTenantPayment",
       "impl": true,
       "file": "internal/api/postpaid.go",
       "stores": [
        "Postgres tenant_payments",
        "Postgres wallet_ledger"
       ]
      },
      {
       "m": "PUT",
       "p": "/v1/operator/tenants/{id}/credit-limit",
       "op": "SetTenantCreditLimit",
       "impl": true,
       "file": "internal/api/postpaid.go",
       "stores": [
        "Postgres tenants"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/senders",
       "op": "ListOperatorTenantSenders",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres sender_ids"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/impersonate",
       "op": "StartImpersonation",
       "impl": "mounted",
       "file": "internal/api/impersonation.go",
       "stores": [
        "Postgres sessions",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/hold",
       "op": "HoldTenant",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/deactivate",
       "op": "DeactivateTenant",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PATCH",
       "p": "/v1/operator/tenants/{id}",
       "op": "UpdateOperatorTenant",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/operator/tenants/{id}/labels",
       "op": "SetTenantLabels",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/labels",
       "op": "GetTenantLabels",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/owner/temporary-password",
       "op": "IssueOwnerTemporaryPassword",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/owner/mfa/reset",
       "op": "ResetTenantOwnerMfa",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/suppressions/lift",
       "op": "LiftOperatorSuppression",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/tenants/{id}",
       "op": "RequestTenantDeletion",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/delete/confirm",
       "op": "ConfirmTenantDeletion",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/delete/cancel",
       "op": "CancelTenantDeletion",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "op-tenant-activity",
     "label": "Activity",
     "route": "/admin/tenants/[id]/activity",
     "page": "src/app/(admin)/admin/tenants/[id]/activity/page.tsx",
     "does": "The tenant's volume per day and the margin on it.",
     "actions": [
      "Date range"
     ],
     "starts": "Loads with GET /v1/operator/usage from ClickHouse message_rollup_hourly.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/usage",
       "op": "GetOperatorUsage",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "ClickHouse message_rollup_hourly"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/margin",
       "op": "GetOperatorMargin",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes",
        "ClickHouse message_rollup_hourly"
       ]
      }
     ]
    },
    {
     "key": "op-tenant-campaigns",
     "label": "Campaign report",
     "route": "/admin/tenants/[id]/campaigns",
     "page": "src/app/(admin)/admin/tenants/[id]/campaigns/page.tsx",
     "does": "The tenant's campaigns with their delivery numbers.",
     "actions": [],
     "starts": "Loads with GET /v1/operator/campaigns, Postgres campaigns plus ClickHouse counts.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/campaigns",
       "op": "ListOperatorCampaigns",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres campaigns",
        "Postgres tenants",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/senders",
       "op": "ListOperatorTenantSenders",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres sender_ids"
       ]
      }
     ]
    },
    {
     "key": "op-tenant-campaign",
     "label": "Tenant campaign",
     "route": "/admin/tenants/[id]/campaigns/[campaignId]",
     "page": "src/app/(admin)/admin/tenants/[id]/campaigns/[campaignId]/page.tsx",
     "does": "One of the tenant's campaigns: its stats and messages.",
     "actions": [],
     "starts": "Loads with GET /v1/operator/campaigns and GET /v1/operator/messages from ClickHouse.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/campaigns",
       "op": "ListOperatorCampaigns",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres campaigns",
        "Postgres tenants",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/messages",
       "op": "ListOperatorMessages",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "ClickHouse messages"
       ]
      }
     ]
    },
    {
     "key": "op-tenant-message",
     "label": "Tenant message",
     "route": "/admin/tenants/[id]/campaigns/[campaignId]/messages/[messageId]",
     "page": "src/app/(admin)/admin/tenants/[id]/campaigns/[campaignId]/messages/[messageId]/page.tsx",
     "does": "One message with its timeline and carrier report. Resolving a message whose outcome is unknown is not built in the backend yet.",
     "actions": [
      "Resolve"
     ],
     "starts": "Loads with GET /v1/operator/messages/{id} from ClickHouse messages and message_events.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/messages/{id}",
       "op": "GetOperatorMessage",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse message_events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/messages/{id}/resolve",
       "op": "ResolveOperatorMessage",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "op-tenant-routing",
     "label": "Routing",
     "route": "/admin/tenants/[id]/routing",
     "page": "src/app/(admin)/admin/tenants/[id]/routing/page.tsx",
     "does": "Which routes this tenant's traffic may use, with pins per tenant and per sender, and the route changes from the audit log. Route sets and pins are not built in the backend yet; today every tenant follows the global route table.",
     "actions": [
      "Route set",
      "Pin route",
      "Pin sender"
     ],
     "starts": "Loads with GET /v1/operator/routes from Postgres routes and GET /v1/operator/audit-log.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/routes",
       "op": "GetRoutes",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/audit-log",
       "op": "GetAuditLog",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/senders",
       "op": "ListOperatorTenantSenders",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres sender_ids"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/route-set",
       "op": "GetTenantRouteSet",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/operator/tenants/{id}/route-set",
       "op": "UpdateTenantRouteSet",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/route-pin",
       "op": "GetTenantRoutePin",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/operator/tenants/{id}/route-pin",
       "op": "SetTenantRoutePin",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/senders/{id}/route-pin",
       "op": "GetSenderRoutePin",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/operator/senders/{id}/route-pin",
       "op": "SetSenderRoutePin",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "op-tenant-rates",
     "label": "Rates",
     "route": "/admin/tenants/[id]/rates",
     "page": "src/app/(admin)/admin/tenants/[id]/rates/page.tsx",
     "does": "This tenant's price overrides. The tenant price list and its history are not built in the backend yet.",
     "actions": [
      "Add override",
      "Edit",
      "Remove"
     ],
     "starts": "Overrides go to POST /v1/operator/rates/overrides, which writes Postgres rate_overrides.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/operator/rates/overrides",
       "op": "CreateRateOverride",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres rate_overrides"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/operator/rates/overrides/{id}",
       "op": "EditRateOverride",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres rate_overrides"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/rates/overrides/{id}",
       "op": "RemoveRateOverride",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres rate_overrides"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/prices",
       "op": "GetTenantPrices",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/prices/history",
       "op": "ListTenantPriceHistory",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "op-tenant-access",
     "label": "Access",
     "route": "/admin/tenants/[id]/access",
     "page": "src/app/(admin)/admin/tenants/[id]/access/page.tsx",
     "does": "Which feature areas the tenant may open or only read. Not built in the backend yet.",
     "actions": [
      "Grant areas"
     ],
     "starts": "Would start with GET /v1/grants/catalogue; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/grants/catalogue",
       "op": "GetGrantCatalogue",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/grants",
       "op": "GetTenantGrants",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/operator/tenants/{id}/grants",
       "op": "UpdateTenantGrants",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "op-tenant-api-keys",
     "label": "API keys",
     "route": "/admin/tenants/[id]/api-keys",
     "page": "src/app/(admin)/admin/tenants/[id]/api-keys/page.tsx",
     "does": "Issue or revoke API keys on behalf of a tenant. Not built in the backend yet; operators use the operator-admin CLI on the server.",
     "actions": [
      "Issue key",
      "Revoke"
     ],
     "starts": "Would start with GET /v1/operator/tenants/{id}/api-keys; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/api-keys",
       "op": "ListTenantApiKeys",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/api-keys",
       "op": "IssueTenantApiKey",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/tenants/{id}/api-keys/{keyId}",
       "op": "RevokeTenantApiKey",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "op-tenant-support",
     "label": "Support",
     "route": "/admin/tenants/[id]/support",
     "page": "src/app/(admin)/admin/tenants/[id]/support/page.tsx",
     "does": "The tenant's support tickets.",
     "actions": [],
     "starts": "Loads with GET /v1/operator/support/tickets from Postgres support_tickets.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/support/tickets",
       "op": "GetOperatorSupportTickets",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres support_tickets"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Labels",
   "items": [
    {
     "key": "op-labels",
     "label": "Labels",
     "route": "/admin/labels",
     "page": "src/app/(admin)/admin/labels/page.tsx",
     "does": "Tags operators put on tenants (for example \"enterprise\" or \"watch\"). The page shows \"not available yet\" because the backend has no label routes.",
     "actions": [
      "New label",
      "Edit",
      "Delete"
     ],
     "starts": "Would start with GET /v1/operator/labels; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/labels",
       "op": "GetTenantLabels",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/labels",
       "op": "CreateTenantLabel",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PATCH",
       "p": "/v1/operator/labels/{id}",
       "op": "UpdateTenantLabel",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/labels/{id}",
       "op": "DeleteTenantLabel",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Live campaigns",
   "items": [
    {
     "key": "op-live",
     "label": "Live campaigns",
     "route": "/admin/live",
     "page": "src/app/(admin)/admin/live/page.tsx",
     "does": "Campaigns running right now across every tenant.",
     "actions": [
      "Filter by tenant"
     ],
     "starts": "Loads with GET /v1/operator/campaigns: Postgres campaigns and tenants, ClickHouse campaign_counts.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/campaigns",
       "op": "ListOperatorCampaigns",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres campaigns",
        "Postgres tenants",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/suggest",
       "op": "SuggestOperatorTenants",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres tenants"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}",
       "op": "GetTenantDetail",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres tenant_channels",
        "ClickHouse message_rollup_hourly"
       ]
      }
     ]
    },
    {
     "key": "op-live-campaign",
     "label": "Live campaign detail",
     "route": "/admin/live/[campaignId]",
     "page": "src/app/(admin)/admin/live/[campaignId]/page.tsx",
     "does": "Progress of one campaign, delivery by channel and the top failure reasons.",
     "actions": [],
     "starts": "Loads with GET /v1/operator/campaigns/{id} from Postgres campaigns and ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/campaigns/{id}",
       "op": "GetOperatorCampaign",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse messages"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Messages",
   "items": [
    {
     "key": "op-messages",
     "label": "Messages",
     "route": "/admin/messages",
     "page": "src/app/(admin)/admin/messages/page.tsx",
     "does": "Search every message on the platform by tenant, number, state and date, and export the result.",
     "actions": [
      "Search",
      "Date range",
      "Export"
     ],
     "starts": "Loads with GET /v1/operator/messages from ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/messages",
       "op": "ListOperatorMessages",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/messages/export",
       "op": "ExportOperatorMessages",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/suggest",
       "op": "SuggestOperatorTenants",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres tenants"
       ]
      }
     ]
    },
    {
     "key": "op-message",
     "label": "Message detail",
     "route": "/admin/messages/[messageId]",
     "page": "src/app/(admin)/admin/messages/[messageId]/page.tsx",
     "does": "One message's timeline and the carrier's delivery report. Resolve is not built in the backend yet.",
     "actions": [
      "Resolve"
     ],
     "starts": "Loads with GET /v1/operator/messages/{id} from ClickHouse messages and message_events.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/messages/{id}",
       "op": "GetOperatorMessage",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse message_events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/messages/{id}/resolve",
       "op": "ResolveOperatorMessage",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Approvals",
   "items": [
    {
     "key": "op-approvals",
     "label": "Approvals",
     "route": "/admin/approvals",
     "page": "src/app/(admin)/admin/approvals/page.tsx",
     "does": "The queue of senders, templates, compliance registrations and RCS agents waiting for review. Approving one lets the tenant send with it; the tenant sees the change live.",
     "actions": [
      "Approve",
      "Reject"
     ],
     "starts": "Loads with GET /v1/operator/approvals from Postgres sender_ids, templates, registrations and rcs_agents.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/approvals",
       "op": "GetApprovalQueue",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres sender_ids",
        "Postgres templates",
        "Postgres registrations",
        "Postgres rcs_agents"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/senders/{id}/approve",
       "op": "ApproveSenderItem",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres sender_ids",
        "Redis events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/senders/{id}/reject",
       "op": "RejectSenderItem",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres sender_ids",
        "Redis events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/templates/{id}/approve",
       "op": "ApproveTemplateItem",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres templates",
        "Redis events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/templates/{id}/reject",
       "op": "RejectTemplateItem",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres templates",
        "Redis events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/registrations/{id}/approve",
       "op": "ApproveRegistrationItem",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres registrations",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/registrations/{id}/reject",
       "op": "RejectRegistrationItem",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres registrations",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/rcs-agents/{id}/approve",
       "op": "ApproveRcsAgent",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/rcs-agents/{id}/reject",
       "op": "RejectRcsAgent",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agents"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Abuse review",
   "items": [
    {
     "key": "op-abuse",
     "label": "Abuse review",
     "route": "/admin/abuse",
     "page": "src/app/(admin)/admin/abuse/page.tsx",
     "does": "Tenants flagged for unusual sending. An operator can throttle, suspend or dismiss the flag.",
     "actions": [
      "Throttle",
      "Suspend",
      "Dismiss"
     ],
     "starts": "Loads with GET /v1/operator/abuse-queue from Postgres tenants.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/abuse-queue",
       "op": "GetAbuseQueue",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/throttle",
       "op": "ThrottleTenant",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/suspend",
       "op": "SuspendTenant",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/dismiss-flag",
       "op": "DismissFlag",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants",
        "Postgres operator_audit_log"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Block list",
   "items": [
    {
     "key": "op-block-list",
     "label": "Block list",
     "route": "/admin/block-list",
     "page": "src/app/(admin)/admin/block-list/page.tsx",
     "does": "Block or unblock a number for every tenant at once. Not built in the backend yet.",
     "actions": [
      "Block number",
      "Unblock"
     ],
     "starts": "Would start with GET /v1/operator/block-list; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/block-list",
       "op": "GetOperatorBlockList",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/block-list",
       "op": "AddOperatorBlockListEntry",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/block-list/{id}",
       "op": "RemoveOperatorBlockListEntry",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Routes",
   "items": [
    {
     "key": "op-routes",
     "label": "Routes",
     "route": "/admin/routes",
     "page": "src/app/(admin)/admin/routes/page.tsx",
     "does": "The route table that decides which carrier connection carries each message, by channel and country, in priority order. The send path reads it for every message after the money is held.",
     "actions": [
      "Add route",
      "Move up",
      "Move down",
      "Enable",
      "Disable",
      "Edit cost",
      "Delete"
     ],
     "starts": "Loads with GET /v1/operator/routes from Postgres routes.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/routes",
       "op": "GetRoutes",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/routes",
       "op": "CreateRoute",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/operator/routes/{id}",
       "op": "UpdateRoute",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/routes/{id}",
       "op": "DeleteRoute",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/routes/{id}/enable",
       "op": "EnableRoute",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/routes/{id}/disable",
       "op": "DisableRoute",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/routes/{id}/move-up",
       "op": "MoveRouteUp",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/routes/{id}/move-down",
       "op": "MoveRouteDown",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/connections",
       "op": "GetConnections",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/route-fallbacks",
       "op": "GetRouteFallbacks",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Connections",
   "items": [
    {
     "key": "op-connections",
     "label": "Connections",
     "route": "/admin/connections",
     "page": "src/app/(admin)/admin/connections/page.tsx",
     "does": "SMPP binds to operators and RCS vendor accounts. Credentials are sealed with AES-GCM before they reach Postgres. Enabling a connection opens its binds; Test opens a bind and reports the result.",
     "actions": [
      "New connection",
      "Edit",
      "Test",
      "Enable",
      "Disable",
      "Delete"
     ],
     "starts": "Loads with GET /v1/operator/connections from Postgres connections.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/connections",
       "op": "GetConnections",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/connections/{id}",
       "op": "GetConnection",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/connections",
       "op": "CreateConnection",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/operator/connections/{id}",
       "op": "UpdateConnection",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/connections/{id}/enable",
       "op": "EnableConnection",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections",
        "Carrier SMPP bind"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/connections/{id}/disable",
       "op": "DisableConnection",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections",
        "Carrier SMPP bind"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/connections/{id}",
       "op": "DeleteConnection",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/connections/{id}/test",
       "op": "TestConnection",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections",
        "Carrier SMPP bind"
       ]
      }
     ]
    },
    {
     "key": "op-connection",
     "label": "Connection detail",
     "route": "/admin/connections/[id]",
     "page": "src/app/(admin)/admin/connections/[id]/page.tsx",
     "does": "One connection with its SMPP sessions and throughput. Session listing and control are not built in the backend yet.",
     "actions": [
      "Session control"
     ],
     "starts": "Loads with GET /v1/operator/connections/{id} from Postgres connections.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/connections/{id}",
       "op": "GetConnection",
       "impl": true,
       "file": "internal/api/connections.go",
       "stores": [
        "Postgres connections"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/connections/{id}/sessions",
       "op": "GetConnectionSessions",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/connections/{id}/sessions/{action}",
       "op": "ControlConnectionSession",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Channels",
   "items": [
    {
     "key": "op-channels",
     "label": "Channels",
     "route": "/admin/channels",
     "page": "src/app/(admin)/admin/channels/page.tsx",
     "does": "Whether each channel runs in test (sandbox) or live mode, the go-live check that proves it is ready, RCS carrier launches and WhatsApp onboardings.",
     "actions": [
      "Run go-live check",
      "RCS launches",
      "WhatsApp onboarding"
     ],
     "starts": "Loads with GET /v1/operator/channels from Postgres channel_checks.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/channels",
       "op": "GetOperatorChannels",
       "impl": true,
       "file": "internal/api/channels.go",
       "stores": [
        "Postgres channel_checks"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/channels/{channel}/go-live-check",
       "op": "RunChannelGoLiveCheck",
       "impl": true,
       "file": "internal/api/channels.go",
       "stores": [
        "Postgres channel_checks"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/rcs-launches",
       "op": "GetOperatorRcsLaunches",
       "impl": true,
       "file": "internal/api/rcs_agents.go",
       "stores": [
        "Postgres rcs_agent_carrier_launches"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/whatsapp/onboarding",
       "op": "GetOperatorWaOnboarding",
       "impl": true,
       "file": "internal/api/whatsapp.go",
       "stores": [
        "Postgres wa_onboardings"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Failure reasons",
   "items": [
    {
     "key": "op-failure-reasons",
     "label": "Rules",
     "route": "/admin/failure-reasons",
     "page": "src/app/(admin)/admin/failure-reasons/page.tsx",
     "does": "The dictionary that turns a carrier's error code into a plain reason the customer can act on.",
     "actions": [
      "New rule",
      "Edit"
     ],
     "starts": "Loads with GET /v1/operator/failure-reasons from Postgres failure_reasons.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/failure-reasons",
       "op": "GetFailureReasons",
       "impl": true,
       "file": "internal/api/failures.go",
       "stores": [
        "Postgres failure_reasons"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/failure-reasons",
       "op": "CreateFailureReason",
       "impl": "mounted",
       "file": "internal/api/failures.go",
       "stores": [
        "Postgres failure_reasons"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/operator/failure-reasons/{id}",
       "op": "UpdateFailureReason",
       "impl": "mounted",
       "file": "internal/api/failures.go",
       "stores": [
        "Postgres failure_reasons"
       ]
      }
     ]
    },
    {
     "key": "op-failure-unmapped",
     "label": "Unmapped codes",
     "route": "/admin/failure-reasons/unmapped",
     "page": "src/app/(admin)/admin/failure-reasons/unmapped/page.tsx",
     "does": "Carrier error codes seen in real traffic that no rule explains yet.",
     "actions": [
      "Create rule"
     ],
     "starts": "Loads with GET /v1/operator/failure-reasons/unmapped from ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/failure-reasons/unmapped",
       "op": "GetUnmappedFailureCodes",
       "impl": true,
       "file": "internal/api/failures.go",
       "stores": [
        "ClickHouse messages"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Rates",
   "items": [
    {
     "key": "op-rates",
     "label": "Rates",
     "route": "/admin/rates",
     "page": "src/app/(admin)/admin/rates/page.tsx",
     "does": "Default prices per channel and country, and per-tenant overrides. The send path prices each message from these.",
     "actions": [
      "Edit default",
      "Add override",
      "Edit override",
      "Remove override",
      "View history"
     ],
     "starts": "Loads with GET /v1/operator/rates from Postgres pricing_rates and rate_overrides.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/rates",
       "op": "GetRateCard",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres pricing_rates",
        "Postgres rate_overrides"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/operator/rates/default",
       "op": "UpdateDefaultRate",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres pricing_rates"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/rates/overrides",
       "op": "CreateRateOverride",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres rate_overrides"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/operator/rates/overrides/{id}",
       "op": "EditRateOverride",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres rate_overrides"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/rates/overrides/{id}",
       "op": "RemoveRateOverride",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres rate_overrides"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants",
       "op": "GetTenants",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/{id}/prices",
       "op": "GetTenantPrices",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "op-rate-history",
     "label": "Rate history",
     "route": "/admin/rates/history",
     "page": "src/app/(admin)/admin/rates/history/page.tsx",
     "does": "Past default rates. Not built in the backend yet.",
     "actions": [],
     "starts": "Would call GET /v1/operator/rates/history; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/rates/history",
       "op": "ListDefaultRateHistory",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "op-meta-rates",
     "label": "WhatsApp Meta rates",
     "route": "/admin/rates/whatsapp",
     "page": "src/app/(admin)/admin/rates/whatsapp/page.tsx",
     "does": "Meta's own WhatsApp conversation charges. Not built in the backend yet.",
     "actions": [
      "Add rate",
      "Delete"
     ],
     "starts": "Would call GET /v1/operator/whatsapp/meta-rates; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/whatsapp/meta-rates",
       "op": "ListMetaRates",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/whatsapp/meta-rates",
       "op": "CreateMetaRate",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "DELETE",
       "p": "/v1/operator/whatsapp/meta-rates/{id}",
       "op": "DeleteMetaRate",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Dashboard",
   "items": [
    {
     "key": "op-dashboard",
     "label": "Dashboard",
     "route": "/admin/usage",
     "page": "src/app/(admin)/admin/usage/page.tsx",
     "does": "Platform traffic: volume trend, top tenants, splits by channel, country and route, and margin. The queue and health panels and the manual queue submit are not built in the backend yet.",
     "actions": [
      "Date range",
      "Submit the queue"
     ],
     "starts": "Loads with GET /v1/operator/usage from ClickHouse message_rollup_hourly and GET /v1/operator/margin.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/usage",
       "op": "GetOperatorUsage",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "ClickHouse message_rollup_hourly"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/margin",
       "op": "GetOperatorMargin",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres routes",
        "ClickHouse message_rollup_hourly"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/queue",
       "op": "GetOperatorQueue",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/health",
       "op": "GetOperatorHealth",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/tenants/{id}/queue/submit",
       "op": "SubmitOperatorTenantQueue",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "System checks",
   "items": [
    {
     "key": "op-checks",
     "label": "System checks",
     "route": "/admin/checks",
     "page": "src/app/(admin)/admin/checks/page.tsx",
     "does": "Installation and stored-data checks and the refund job. Not built in the backend yet; the reconciler that refunds expired messages runs on its own every 15 minutes.",
     "actions": [
      "Run refund job"
     ],
     "starts": "Would call GET /v1/operator/install-check; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/install-check",
       "op": "GetOperatorInstallCheck",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/data-check",
       "op": "GetOperatorDataCheck",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/refund-job/runs",
       "op": "StartRefundJob",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/refund-job/runs/latest",
       "op": "GetLatestRefundJobRun",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Compliance",
   "items": [
    {
     "key": "op-compliance",
     "label": "Compliance",
     "route": "/admin/compliance",
     "page": "src/app/(admin)/admin/compliance/page.tsx",
     "does": "Proof of which tenant accepted which compliance document, with export. Not built in the backend yet.",
     "actions": [
      "Export"
     ],
     "starts": "Would call GET /v1/operator/compliance/acceptances; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/compliance/acceptances",
       "op": "ListOperatorComplianceAcceptances",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/compliance/acceptances/export",
       "op": "ExportOperatorComplianceAcceptances",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants/suggest",
       "op": "SuggestOperatorTenants",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres tenants"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Audit",
   "items": [
    {
     "key": "op-audit",
     "label": "Audit",
     "route": "/admin/audit",
     "page": "src/app/(admin)/admin/audit/page.tsx",
     "does": "What operators changed and what tenant users did, with CSV exports.",
     "actions": [
      "Operator log",
      "User activity",
      "Export CSV"
     ],
     "starts": "Loads with GET /v1/operator/audit-log from Postgres operator_audit_log and GET /v1/operator/user-activity from user_activity.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/audit-log",
       "op": "GetAuditLog",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/audit-log/export",
       "op": "ExportAuditLog",
       "impl": true,
       "file": "internal/api/exports.go",
       "stores": [
        "Postgres operator_audit_log"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/user-activity",
       "op": "GetUserActivity",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres user_activity"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/user-activity/export",
       "op": "ExportUserActivity",
       "impl": true,
       "file": "internal/api/exports.go",
       "stores": [
        "Postgres user_activity"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants",
       "op": "GetTenants",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Manual",
   "items": [
    {
     "key": "op-manual",
     "label": "Manual",
     "route": "/admin/manual",
     "page": "src/app/(admin)/admin/manual/page.tsx",
     "does": "The operator handbook: start and tenants, safety and approvals, sending, money and the console. Static text.",
     "actions": [],
     "starts": "Makes no backend calls of its own.",
     "ops": []
    }
   ]
  },
  {
   "group": "Support",
   "items": [
    {
     "key": "op-support",
     "label": "Support",
     "route": "/admin/support",
     "page": "src/app/(admin)/admin/support/page.tsx",
     "does": "Every tenant's support tickets in one queue.",
     "actions": [
      "Filter by tenant"
     ],
     "starts": "Loads with GET /v1/operator/support/tickets from Postgres support_tickets.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/support/tickets",
       "op": "GetOperatorSupportTickets",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres support_tickets"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/tenants",
       "op": "GetTenants",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres tenants"
       ]
      }
     ]
    },
    {
     "key": "op-support-ticket",
     "label": "Ticket detail",
     "route": "/admin/support/[id]",
     "page": "src/app/(admin)/admin/support/[id]/page.tsx",
     "does": "Reply to a ticket, resolve it or reopen it.",
     "actions": [
      "Reply",
      "Resolve",
      "Reopen"
     ],
     "starts": "Loads with GET /v1/operator/support/tickets/{id}.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/support/tickets/{id}",
       "op": "GetOperatorSupportTicket",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres support_tickets",
        "Postgres support_messages"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/support/tickets/{id}/messages",
       "op": "AddOperatorSupportMessage",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres support_messages"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/support/tickets/{id}/resolve",
       "op": "ResolveSupportTicket",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres support_tickets"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/support/tickets/{id}/reopen",
       "op": "ReopenSupportTicket",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres support_tickets"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Operators",
   "items": [
    {
     "key": "op-operators",
     "label": "Operators",
     "route": "/admin/operators",
     "page": "src/app/(admin)/admin/operators/page.tsx",
     "does": "Operator accounts, and adding one with a one-time password. Not built in the backend yet; operators are created with the operator-admin CLI.",
     "actions": [
      "Add operator"
     ],
     "starts": "Would call GET /v1/operator/operators; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/operators",
       "op": "ListOperators",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/operators",
       "op": "CreateOperator",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Security",
   "items": [
    {
     "key": "op-security",
     "label": "Security",
     "route": "/admin/security",
     "page": "src/app/(admin)/admin/security/page.tsx",
     "does": "The operator's own two-step sign-in.",
     "actions": [
      "Turn on two-step",
      "Confirm",
      "Turn off"
     ],
     "starts": "Loads with GET /v1/operator/me; enrolment calls POST /v1/operator/mfa/enroll.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/me",
       "op": "GetOperatorMe",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres operator_users"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/mfa/enroll",
       "op": "OperatorEnrollMfa",
       "impl": true,
       "file": "internal/api/operator_mfa.go",
       "stores": [
        "Postgres operator_users"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/mfa/confirm",
       "op": "OperatorConfirmMfa",
       "impl": true,
       "file": "internal/api/operator_mfa.go",
       "stores": [
        "Postgres operator_users"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/operator/mfa/disable",
       "op": "OperatorDisableMfa",
       "impl": true,
       "file": "internal/api/operator_mfa.go",
       "stores": [
        "Postgres operator_users"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Brand",
   "items": [
    {
     "key": "op-brand",
     "label": "Brand",
     "route": "/admin/brand",
     "page": "src/app/(admin)/admin/brand/page.tsx",
     "does": "The platform name and logo. The page shows \"not available yet\" because the backend has no operator branding routes.",
     "actions": [
      "Save",
      "Upload logo"
     ],
     "starts": "Would call GET /v1/operator/branding; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/branding",
       "op": "GetOperatorBranding",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "PUT",
       "p": "/v1/operator/branding",
       "op": "PutOperatorBranding",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/operator/branding/logo",
       "op": "UploadOperatorBrandingLogo",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  },
  {
   "group": "Sign-in",
   "items": [
    {
     "key": "op-login",
     "label": "Operator sign-in",
     "route": "/operator/login",
     "page": "src/app/(operator-auth)/operator/login/page.tsx",
     "does": "Sign-in for platform staff, separate from tenant sign-in. Redis limits failed attempts.",
     "actions": [
      "Sign in"
     ],
     "starts": "Calls POST /v1/operator/login, which checks Postgres operator_users and writes operator_sessions.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/operator/login",
       "op": "OperatorLogin",
       "impl": true,
       "file": "internal/api/operator.go",
       "stores": [
        "Postgres operator_users",
        "Postgres operator_sessions",
        "Redis login limit"
       ]
      }
     ]
    },
    {
     "key": "op-login-mfa",
     "label": "Operator two-step code",
     "route": "/operator/login/mfa",
     "page": "src/app/(operator-auth)/operator/login/mfa/page.tsx",
     "does": "The authenticator code that finishes an operator sign-in.",
     "actions": [
      "Verify"
     ],
     "starts": "Calls POST /v1/operator/login/mfa.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/operator/login/mfa",
       "op": "OperatorVerifyMfa",
       "impl": true,
       "file": "internal/api/operator_mfa.go",
       "stores": [
        "Postgres operator_users",
        "Postgres operator_sessions"
       ]
      }
     ]
    },
    {
     "key": "op-change-password",
     "label": "Operator change password",
     "route": "/operator/change-password",
     "page": "src/app/(operator-auth)/operator/change-password/page.tsx",
     "does": "Forced password change for an operator with a temporary password. Not built in the backend yet.",
     "actions": [
      "Save password",
      "Sign out"
     ],
     "starts": "Would call POST /v1/operator/password; not built yet.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/operator/password",
       "op": "ChangeOperatorPassword",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    }
   ]
  }
 ],
 "api": [
  {
   "group": "Public API (API key)",
   "items": [
    {
     "key": "api-send",
     "label": "Send a message",
     "route": "POST /v1/messages",
     "page": "",
     "does": "The customer's server sends one message with an API key. The backend checks the key's scope, the idempotency key and the send rate, then batches concurrent sends per tenant, runs the send gate, holds the money, writes the message to ClickHouse and the send journal, and answers before the carrier is called. The SMPP bind submits it next and the delivery receipt settles the charge.",
     "actions": [
      "Idempotency-Key header",
      "Webhooks on delivery"
     ],
     "starts": "POST /v1/messages → SendMessage in messages.go → sending.Service.Send through the Coalescer.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/messages",
       "op": "SendMessage",
       "impl": true,
       "file": "internal/api/messages.go",
       "stores": [
        "Postgres idempotency_keys",
        "Postgres wallet_ledger",
        "Redis send rate",
        "ClickHouse messages",
        "Disk send journal",
        "Carrier SMPP bind"
       ]
      }
     ]
    },
    {
     "key": "api-read",
     "label": "Read messages and campaigns",
     "route": "GET /v1/messages, /v1/campaigns",
     "page": "",
     "does": "Keys with read:messages or read:logs can poll message states and campaign reports, the same data the dashboard shows.",
     "actions": [],
     "starts": "Reads ClickHouse messages and campaign_counts, and Postgres campaigns.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/messages",
       "op": "ListMessages",
       "impl": true,
       "file": "internal/api/messages.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse email_events"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/messages/{id}",
       "op": "GetMessage",
       "impl": true,
       "file": "internal/api/messages.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse email_events"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns",
       "op": "ListCampaigns",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}",
       "op": "GetCampaign",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "Postgres campaigns",
        "ClickHouse campaign_counts"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/campaigns/{id}/messages",
       "op": "ListCampaignMessages",
       "impl": true,
       "file": "internal/api/campaigns.go",
       "stores": [
        "ClickHouse messages"
       ]
      }
     ]
    },
    {
     "key": "api-discovery",
     "label": "Look up templates, senders and contacts",
     "route": "GET /v1/templates, /v1/sender-ids, /v1/contacts",
     "page": "",
     "does": "An India send must quote a registered template, so a key with read:messages can list the templates and approved senders it may use.",
     "actions": [],
     "starts": "Reads Postgres templates, sender_ids and contacts.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/templates",
       "op": "ListTemplates",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/templates/{id}",
       "op": "GetTemplate",
       "impl": true,
       "file": "internal/api/templates.go",
       "stores": [
        "Postgres templates"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids",
       "op": "ListSenderIds",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids",
        "ClickHouse messages"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/sender-ids/{id}",
       "op": "GetSenderId",
       "impl": true,
       "file": "internal/api/senders.go",
       "stores": [
        "Postgres sender_ids"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/contacts",
       "op": "ListContacts",
       "impl": true,
       "file": "internal/api/audience.go",
       "stores": [
        "Postgres contacts",
        "Postgres contact_list_members",
        "Postgres number_lookups"
       ]
      }
     ]
    },
    {
     "key": "api-reporting",
     "label": "Journeys and analytics",
     "route": "GET /v1/automation/journeys, /v1/analytics",
     "page": "",
     "does": "Read-only reporting for integrations: journeys need read:logs, analytics and scheduled reports need read:analytics.",
     "actions": [],
     "starts": "Reads Postgres journeys and scheduled_reports, and ClickHouse rollups.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/automation/journeys",
       "op": "ListJourneys",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/automation/journeys/{id}",
       "op": "GetJourney",
       "impl": true,
       "file": "internal/api/journeys.go",
       "stores": [
        "Postgres journeys",
        "Postgres journey_enrollments"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/analytics",
       "op": "GetAnalytics",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "ClickHouse messages",
        "ClickHouse message_rollup_hourly"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/analytics/reports",
       "op": "ListScheduledReports",
       "impl": true,
       "file": "internal/api/analytics.go",
       "stores": [
        "Postgres scheduled_reports"
       ]
      }
     ]
    },
    {
     "key": "api-webhooks",
     "label": "Manage webhooks",
     "route": "/v1/developer/webhooks",
     "page": "",
     "does": "A key with webhooks:manage can register, change and test its own webhook endpoints without the dashboard.",
     "actions": [],
     "starts": "Reads and writes Postgres webhook_endpoints and webhook_events.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/developer/webhooks",
       "op": "ListWebhookEndpoints",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/developer/webhooks",
       "op": "CreateWebhookEndpoint",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/developer/webhooks/{id}",
       "op": "GetWebhookEndpoint",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      },
      {
       "m": "PATCH",
       "p": "/v1/developer/webhooks/{id}",
       "op": "UpdateWebhookEndpoint",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      },
      {
       "m": "DELETE",
       "p": "/v1/developer/webhooks/{id}",
       "op": "DeleteWebhookEndpoint",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_endpoints"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/developer/webhooks/{id}/events",
       "op": "ListWebhookEvents",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/developer/webhooks/{id}/test-event",
       "op": "SendWebhookTestEvent",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_events"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/developer/webhooks/{id}/events/{eventId}/resend",
       "op": "ResendWebhookEvent",
       "impl": true,
       "file": "internal/api/developer.go",
       "stores": [
        "Postgres webhook_events"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Live updates",
   "items": [
    {
     "key": "api-events",
     "label": "Tenant event stream",
     "route": "GET /v1/events",
     "page": "",
     "does": "Server-sent events that push message, campaign and approval changes to the open dashboard. Redis pub/sub carries them to whichever process holds the connection.",
     "actions": [],
     "starts": "The browser opens /api/events, which the frontend proxies to GET /v1/events.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/events",
       "op": "streamEvents",
       "impl": "mounted",
       "file": "internal/api/events.go",
       "stores": [
        "Redis tenant events channel"
       ]
      }
     ]
    },
    {
     "key": "api-operator-events",
     "label": "Operator event stream",
     "route": "GET /v1/operator/events",
     "page": "",
     "does": "The same stream for the operator console: new approvals, abuse flags and tickets.",
     "actions": [],
     "starts": "The browser opens /api/operator/events, proxied to GET /v1/operator/events.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/events",
       "op": "streamOperatorEvents",
       "impl": "mounted",
       "file": "internal/api/events.go",
       "stores": [
        "Redis operator events channel"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Carrier and provider callbacks",
   "items": [
    {
     "key": "api-rcs-webhook",
     "label": "RCS delivery reports",
     "route": "POST /v1/carrier-webhooks/rcs/{vendor}/{token}",
     "page": "",
     "does": "RCS vendors (Airtel, Vi, Jio, Google, Trustsignal) post delivery and read reports here. The secret token in the path and an IP allowlist prove the caller; the backend finds the message by its carrier reference and settles it: delivered keeps the charge, failed refunds it.",
     "actions": [],
     "starts": "receiveRCSWebhook in carrier_webhooks.go finds the message in ClickHouse and settles it through the sending service.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/carrier-webhooks/rcs/{vendor}/{token}",
       "op": "receiveRCSWebhook",
       "impl": "mounted",
       "file": "internal/api/carrier_webhooks.go",
       "stores": [
        "ClickHouse messages",
        "Postgres templates",
        "Postgres wallet_ledger",
        "Redis events"
       ]
      }
     ]
    },
    {
     "key": "api-whatsapp-webhook",
     "label": "WhatsApp webhook",
     "route": "/v1/webhooks/whatsapp",
     "page": "",
     "does": "Meta verifies the endpoint with a GET challenge, then posts message statuses and inbound messages, signed with the app secret. Each event is claimed once so a retry from Meta is not applied twice. The WhatsApp provider is still a fake in this build.",
     "actions": [],
     "starts": "receiveWhatsAppWebhook in whatsapp.go checks the signature, then records the event in Postgres provider_event_receipts.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/webhooks/whatsapp",
       "op": "verifyWhatsAppWebhook",
       "impl": "mounted",
       "file": "internal/api/whatsapp.go",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/webhooks/whatsapp",
       "op": "receiveWhatsAppWebhook",
       "impl": "mounted",
       "file": "internal/api/whatsapp.go",
       "stores": [
        "Postgres provider_event_receipts",
        "ClickHouse messages"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Public pages",
   "items": [
    {
     "key": "api-unsubscribe",
     "label": "Email unsubscribe",
     "route": "/unsubscribe/[token]",
     "page": "src/app/(auth-neutral)/unsubscribe/[token]/page.tsx",
     "does": "The link at the foot of every marketing email. The recipient confirms and the contact's email consent is set to opted out, so the send gate skips that address from then on.",
     "actions": [
      "Unsubscribe"
     ],
     "starts": "Loads with GET /v1/public/unsubscribe/{token} from Postgres email_unsubscribe_tokens.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/public/unsubscribe/{token}",
       "op": "GetPublicUnsubscribe",
       "impl": true,
       "file": "internal/api/email.go",
       "stores": [
        "Postgres email_unsubscribe_tokens"
       ]
      },
      {
       "m": "POST",
       "p": "/v1/public/unsubscribe/{token}",
       "op": "ConfirmPublicUnsubscribe",
       "impl": true,
       "file": "internal/api/email.go",
       "stores": [
        "Postgres email_unsubscribe_tokens",
        "Postgres contacts"
       ]
      }
     ]
    },
    {
     "key": "api-consent-form",
     "label": "Consent form",
     "route": "/consent/[token]",
     "page": "src/app/consent/[token]/page.tsx",
     "does": "A public opt-in form: the person enters a number, receives a code and confirms. Not built in the backend yet.",
     "actions": [
      "Send code",
      "Submit"
     ],
     "starts": "Would start with GET /v1/public/consent-forms/{token}; not built yet.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/public/consent-forms/{token}",
       "op": "GetPublicConsentForm",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/public/consent-forms/{token}/code",
       "op": "SendPublicConsentFormCode",
       "impl": "new",
       "file": "",
       "stores": []
      },
      {
       "m": "POST",
       "p": "/v1/public/consent-forms/{token}/submit",
       "op": "SubmitPublicConsentForm",
       "impl": "new",
       "file": "",
       "stores": []
      }
     ]
    },
    {
     "key": "api-public-branding",
     "label": "Public branding",
     "route": "GET /v1/branding/public",
     "page": "",
     "does": "The white-label brand for a sign-in host, read before anyone is signed in.",
     "actions": [],
     "starts": "Reads Postgres tenant_branding by host name.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/branding/public",
       "op": "GetPublicBranding",
       "impl": "mounted",
       "file": "internal/api/branding.go",
       "stores": [
        "Postgres tenant_branding"
       ]
      }
     ]
    },
    {
     "key": "api-media",
     "label": "Media files",
     "route": "GET /v1/media/{id}/{filename}",
     "page": "",
     "does": "Serves uploaded images and files (RCS cards, logos) by id, so carriers and handsets can fetch them. Tracked short links redirect through GET /l/{code}, outside /v1.",
     "actions": [],
     "starts": "Reads Postgres media_assets and the file from the media store on disk.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/media/{id}/{filename}",
       "op": "serveMedia",
       "impl": "mounted",
       "file": "internal/api/media.go",
       "stores": [
        "Postgres media_assets",
        "Disk media store"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Auth",
   "items": [
    {
     "key": "api-logout",
     "label": "Sign out (server side)",
     "route": "POST /v1/auth/logout",
     "page": "",
     "does": "Ends the session in Postgres. The dashboard's Sign out button does not call it today: it only deletes the session cookie, so the session stays valid on the server until it expires.",
     "actions": [],
     "starts": "Logout in auth.go deletes the row in Postgres sessions.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/auth/logout",
       "op": "Logout",
       "impl": true,
       "file": "internal/api/auth.go",
       "stores": [
        "Postgres sessions"
       ]
      }
     ]
    }
   ]
  },
  {
   "group": "Backend only, no screen yet",
   "items": [
    {
     "key": "api-wallet-topup",
     "label": "Wallet top-up and auto-recharge",
     "route": "POST /v1/wallet/topup",
     "page": "",
     "does": "Built in the backend but not in the frontend contract: billing and payments are on hold, so no screen calls these. Credit comes from an operator instead.",
     "actions": [],
     "starts": "TopUpWallet in wallet.go would charge a saved card and append to Postgres wallet_ledger.",
     "ops": [
      {
       "m": "POST",
       "p": "/v1/wallet/topup",
       "op": "TopUpWallet",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres payment_methods",
        "Postgres wallet_ledger"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/wallet/auto-recharge",
       "op": "ListAutoRecharge",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres auto_recharge_configs"
       ]
      },
      {
       "m": "PUT",
       "p": "/v1/wallet/auto-recharge",
       "op": "UpdateAutoRecharge",
       "impl": true,
       "file": "internal/api/wallet.go",
       "stores": [
        "Postgres auto_recharge_configs"
       ]
      }
     ]
    },
    {
     "key": "api-registration",
     "label": "One registration",
     "route": "GET /v1/registrations/{id}",
     "page": "",
     "does": "Reads a single compliance registration. The screens use the list instead.",
     "actions": [],
     "starts": "Reads Postgres registrations.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/registrations/{id}",
       "op": "GetRegistration",
       "impl": true,
       "file": "internal/api/registrations.go",
       "stores": [
        "Postgres registrations"
       ]
      }
     ]
    },
    {
     "key": "api-operator-extras",
     "label": "Operator journeys and message summary",
     "route": "GET /v1/operator/journeys, /v1/operator/messages/summary",
     "page": "",
     "does": "Cross-tenant journey list and a message count summary, mounted for the console but not used by any screen yet.",
     "actions": [],
     "starts": "Read Postgres journeys and ClickHouse messages.",
     "ops": [
      {
       "m": "GET",
       "p": "/v1/operator/journeys",
       "op": "listOperatorJourneys",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "Postgres journeys",
        "Postgres tenants"
       ]
      },
      {
       "m": "GET",
       "p": "/v1/operator/messages/summary",
       "op": "operatorMessageSummary",
       "impl": "mounted",
       "file": "internal/api/operator_sends.go",
       "stores": [
        "ClickHouse messages"
       ]
      }
     ]
    }
   ]
  }
 ]
};
