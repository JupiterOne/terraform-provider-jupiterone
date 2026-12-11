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
# Store the link in a secret account parameter and reference it from the
# action, so the link stays out of the rule and can be rotated in one place.
# The parameter's value is still written to the Terraform state file, so
# protect the state, or create the parameter outside Terraform and reference
# its name as a literal: "{{param.teams_alerts_webhook}}".
#
# A literal webhook URL in webhookUrl also works, but then sits in your HCL.
variable "teams_webhook_url" {
  type      = string
  sensitive = true
}

resource "jupiterone_account_parameter" "teams" {
  name       = "teams_alerts_webhook"
  value      = var.teams_webhook_url
  value_type = "string"
  secret     = true
}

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
          # Renders as "{{param.teams_alerts_webhook}}". "${...}" is Terraform
          # interpolation; to send a literal "${" (as in a J1QL parameter,
          # "${ param.x }"), write "$${".
          "webhookUrl" : "{{param.${jupiterone_account_parameter.teams.name}}}",
          "body" : "**Affected items:**\n\n- {{queries.query0.data|mapProperty('displayName')|join('\n- ')}}"
        })
      ]
    }
  ]
}
