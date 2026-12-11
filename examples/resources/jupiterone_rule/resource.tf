resource "jupiterone_rule" "unencrypted_critical_data_stores" {
  name             = "unencrypted-critical-data-stores"
  description      = "Unencrypted data store with classification label of 'critical' or 'sensitive' or 'confidential' or 'restricted'"
  polling_interval = "ONE_DAY"

  question {
    queries {
      name    = "query0"
      query   = "Find DataStore with classification=('critical' or 'sensitive' or 'confidential' or 'restricted') and encrypted!=true"
      version = "v1"
    }
  }

  tags = ["exampletag"]

  outputs = [
    "queries.query0.total",
    "alertLevel"
  ]

  operations = [
    {
      when = jsonencode({
        "type" : "FILTER",
        "condition" : [
          "AND",
          [
            "queries.query0.total",
            "<",
            1000
          ]
        ]
      }),
      actions = [
        jsonencode({
          "targetValue" : "INFO",
          "type" : "SET_PROPERTY",
          "targetProperty" : "alertLevel"
        }),
        jsonencode({
          "type" : "CREATE_ALERT"
        })
      ]
    }
  ]
}


resource "jupiterone_rule" "users_without_mfa" {
  name             = "users-without-mfa"
  description      = "Users who do not have mfa enabled."
  polling_interval = "ONE_DAY"

  question_id = jupiterone_question.users_without_mfa.id

  tags = ["critical"]

  outputs = [
    "queries.query0.total",
    "alertLevel"
  ]

  operations = [
    {
      when = jsonencode({
        "type" : "FILTER",
        "condition" : "{{queries.query0.total != 0}}"
      }),
      actions = [
        jsonencode({
          "targetValue" : "INFO",
          "type" : "SET_PROPERTY",
          "targetProperty" : "alertLevel"
        }),
        jsonencode({
          "type" : "CREATE_ALERT"
        })
      ]
    }
  ]
}

resource "jupiterone_rule" "unencrypted_critical_data_stores_jira" {
  name             = "users-without-mfa-jira"
  description      = "Create Jira when there are unencrypter dat astores."
  polling_interval = "ONE_DAY"

  question {
    queries {
      name    = "query0"
      query   = "Find DataStore with classification=('critical' or 'sensitive' or 'confidential' or 'restricted') and encrypted!=true"
      version = "v1"
    }
  }

  tags = ["critical"]

  outputs = [
    "queries.query0.total",
    "alertLevel"
  ]

  operations = [
    {
      when = jsonencode({
        "type" : "FILTER",
        "condition" : [
          "AND",
          [
            "queries.query0.total",
            ">",
            0
          ]
        ]
      }),
      actions = [
        jsonencode({
          "integrationInstanceId" : "ec1a4975-7196-4f15-9466-2119c9d4aa19",
          "id" : "a886f8a1-a433-41b9-8adf-9b2386b0147f",
          "type" : "CREATE_JIRA_TICKET",
          "entityClass" : "Test",
          "summary" : "You have unencrypted data stores",
          "issueType" : "Task",
          "project" : "SEC",
          "autoResolve" : true,
          "updateContentOnChanges" : false,
          "resolvedStatus" : "Done",
          "additionalFields" : {
            "description" : {
              "type" : "doc",
              "version" : 1,
              "content" : [
                {
                  "type" : "paragraph",
                  "content" : [
                    {
                      "type" : "text",
                      "text" : "{{alertWebLink}}\n\n**Affected Items:**\n\n* {{queries.query0.data|mapProperty('displayName')|join('\n* ')}}\n* {{queries.query0.data|mapProperty('tag.AccountName')|join('\n* ')}}"
                    }
                  ]
                }
              ]
            }
          }
        })
      ]
    }
  ]
}


# Posts to a Microsoft Teams channel. In Teams, add the "Send webhook alerts
# from anyone to Teams" workflow to the channel and copy its webhook link.
#
# Save the link as a secret account parameter outside Terraform (Settings >
# Account Parameters, or the rule editor's Webhook field) and reference it by
# name. The link then stays out of your HCL and state file, and can be rotated
# in one place. A secret jupiterone_account_parameter also works, but its
# value is written to the state file and, because the API never returns a
# secret value, every plan shows it as changed. A literal webhook URL in
# webhookUrl also works, but then sits in your HCL.
resource "jupiterone_rule" "unencrypted_critical_data_stores_teams" {
  name             = "unencrypted-critical-data-stores-teams"
  description      = "Unencrypted data stores holding critical or sensitive data."
  polling_interval = "ONE_DAY"

  question {
    queries {
      name    = "query0"
      query   = "Find DataStore with classification=('critical' or 'sensitive') and encrypted!=true"
      version = "v1"
    }
  }

  outputs = [
    "queries.query0.total",
    "alertLevel"
  ]

  operations = [
    {
      when = jsonencode({
        "type" : "FILTER",
        "condition" : [
          "AND",
          [
            "queries.query0.total",
            ">",
            0
          ]
        ]
      }),
      actions = [
        jsonencode({
          "targetValue" : "HIGH",
          "type" : "SET_PROPERTY",
          "targetProperty" : "alertLevel"
        }),
        jsonencode({
          "type" : "CREATE_ALERT"
        }),
        jsonencode({
          "type" : "SEND_TEAMS_MESSAGE",
          # Only "${" is special in HCL strings; write "$${" for a literal one,
          # as in a J1QL parameter: "$${ param.x }".
          "webhookUrl" : "{{param.teams_alerts_webhook}}",
          "body" : "**Affected items:**\n\n- {{queries.query0.data|mapProperty('displayName')|join('\n- ')}}"
        })
      ]
    }
  ]
}
