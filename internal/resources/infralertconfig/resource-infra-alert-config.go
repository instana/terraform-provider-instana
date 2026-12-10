package infralertconfig

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/instana/instana-go-client/api"
	"github.com/instana/instana-go-client/client"
	"github.com/instana/instana-go-client/shared/rest"
	tag "github.com/instana/instana-go-client/shared/tagfilter"
	common "github.com/instana/instana-go-client/shared/types"
	"github.com/instana/terraform-provider-instana/internal/resourcehandle"
	"github.com/instana/terraform-provider-instana/internal/shared"
	"github.com/instana/terraform-provider-instana/internal/shared/tagfilter"
	"github.com/instana/terraform-provider-instana/internal/util"
)

// NewInfraAlertConfigResourceHandle creates a new instance of the infrastructure alert configuration resource
func NewInfraAlertConfigResourceHandle() resourcehandle.ResourceHandle[*api.InfraAlertConfig] {
	return &infraAlertConfigResource{
		metaData: resourcehandle.ResourceMetaData{
			ResourceName:  ResourceInstanaInfraAlertConfig,
			Schema:        buildInfraAlertConfigSchema(),
			SchemaVersion: 3,
		},
	}
}

// buildInfraAlertConfigSchema constructs the Terraform schema for the infrastructure alert config resource
func buildInfraAlertConfigSchema() schema.Schema {
	return schema.Schema{
		Description: InfraAlertConfigDescResource,
		Attributes: map[string]schema.Attribute{
			InfraAlertConfigFieldID: schema.StringAttribute{
				Description: InfraAlertConfigDescID,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			InfraAlertConfigFieldName: schema.StringAttribute{
				Description: InfraAlertConfigDescName,
				Required:    true,
			},
			InfraAlertConfigFieldDescription: schema.StringAttribute{
				Description: InfraAlertConfigDescDescription,
				Required:    true,
			},
			InfraAlertConfigFieldTagFilter: schema.StringAttribute{
				Description: InfraAlertConfigDescTagFilter,
				Optional:    true,
			},
			InfraAlertConfigFieldGroupBy: schema.SetAttribute{
				Description: InfraAlertConfigDescGroupBy,
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
			},
			InfraAlertConfigFieldGranularity: schema.Int64Attribute{
				Description: InfraAlertConfigDescGranularity,
				Required:    true,
			},
			InfraAlertConfigFieldGracePeriod: schema.Int64Attribute{
				Description: InfraAlertConfigDescGracePeriod,
				Optional:    true,
			},
			InfraAlertConfigFieldEvaluationType: schema.StringAttribute{
				Description: InfraAlertConfigDescEvaluationType,
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(string(api.EvaluationTypeCustom)),
				Validators: []validator.String{
					stringvalidator.OneOf(api.SupportedInfraAlertEvaluationTypes.ToStringSlice()...),
				},
			},
			InfraAlertConfigFieldTriggering: schema.BoolAttribute{
				Description: InfraAlertConfigDescTriggering,
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			InfraAlertConfigFieldRuleLogicalOperator: schema.StringAttribute{
				Description: InfraAlertConfigDescRuleLogicalOperator,
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(RuleLogicalOperatorAND),
				Validators: []validator.String{
					stringvalidator.OneOf(RuleLogicalOperatorAND, RuleLogicalOperatorOR),
				},
			},
			InfraAlertConfigFieldEnabled: schema.BoolAttribute{
				Description: InfraAlertConfigDescEnabled,
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(InfraAlertConfigDefaultEnabled),
			},
			InfraAlertConfigFieldCustomPayloadField: shared.GetCustomPayloadFieldsSchema(),
			InfraAlertConfigFieldRules:              buildRulesSchema(),
			InfraAlertConfigFieldAlertChannels:      buildAlertChannelsSchema(),
			InfraAlertConfigFieldTimeThreshold:      buildTimeThresholdSchema(),
		},
	}
}

// buildRulesSchema constructs the schema for rules configuration as a list (max 5 items)
func buildRulesSchema() schema.ListNestedAttribute {
	// genericRule is the only rule type supported by the Instana backend for Infrastructure
	// Smart Alerts, so every list entry must set it. Otherwise an empty entry (rules = [{}])
	// would be dropped when mapping to the API and cause an inconsistent result after apply.
	// The shared schema is Optional because the v2 prior schema reuses it.
	genericRule := buildGenericRuleSchema()
	genericRule.Required = true
	genericRule.Optional = false

	return schema.ListNestedAttribute{
		Description: InfraAlertConfigDescRules,
		Optional:    true,
		Validators: []validator.List{
			listvalidator.SizeBetween(1, MaxRulesCount),
		},
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				InfraAlertConfigFieldGenericRule: genericRule,
			},
		},
	}
}

// buildGenericRuleSchema constructs the schema for generic rule configuration
func buildGenericRuleSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: InfraAlertConfigDescGenericRule,
		Optional:    true,
		Attributes: map[string]schema.Attribute{
			InfraAlertConfigFieldMetricName: schema.StringAttribute{
				Description: InfraAlertConfigDescMetricName,
				Required:    true,
			},
			InfraAlertConfigFieldEntityType: schema.StringAttribute{
				Description: InfraAlertConfigDescEntityType,
				Required:    true,
			},
			InfraAlertConfigFieldAggregation: schema.StringAttribute{
				Description: InfraAlertConfigDescAggregation,
				Required:    true,
			},
			InfraAlertConfigFieldCrossSeriesAggregation: schema.StringAttribute{
				Description: InfraAlertConfigDescCrossSeriesAggregation,
				Required:    true,
			},
			InfraAlertConfigFieldRegex: schema.BoolAttribute{
				Description: InfraAlertConfigDescRegex,
				Optional:    true,
				Computed:    true,
			},
			InfraAlertConfigFieldThresholdOperator: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: InfraAlertConfigDescThresholdOperator,
				Validators: []validator.String{
					stringvalidator.OneOf(">", ">=", "<", "<=", "OUTSIDE", "BETWEEN"),
				},
			},
			InfraAlertConfigFieldThreshold: schema.SingleNestedAttribute{
				Description: InfraAlertConfigDescThreshold,
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					ResourceFieldThresholdRuleWarningSeverity:  shared.StaticAndAdaptiveThresholdAttributeSchema(),
					ResourceFieldThresholdRuleCriticalSeverity: shared.StaticAndAdaptiveThresholdAttributeSchema(),
				},
			},
			InfraAlertConfigFieldMetricGroupBy: schema.SetAttribute{
				Description: InfraAlertConfigDescMetricGroupBy,
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
			},
			InfraAlertConfigFieldMetricTagFilter: schema.StringAttribute{
				Description: InfraAlertConfigDescMetricTagFilter,
				Optional:    true,
			},
		},
	}
}

// buildAlertChannelsSchema constructs the schema for alert channels configuration
func buildAlertChannelsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: InfraAlertConfigDescAlertChannels,
		Optional:    true,
		Attributes: map[string]schema.Attribute{
			ResourceFieldThresholdRuleWarningSeverity: schema.SetAttribute{
				Optional:    true,
				Description: InfraAlertConfigDescAlertChannelIDs,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
			ResourceFieldThresholdRuleCriticalSeverity: schema.SetAttribute{
				Optional:    true,
				Description: InfraAlertConfigDescAlertChannelIDs,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
		},
	}
}

// buildTimeThresholdSchema constructs the schema for time threshold configuration
func buildTimeThresholdSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: InfraAlertConfigDescTimeThreshold,
		Required:    true,
		Attributes: map[string]schema.Attribute{
			InfraAlertConfigFieldTimeThresholdViolationsInSequence: schema.SingleNestedAttribute{
				Description: InfraAlertConfigDescViolationsInSequence,
				Required:    true,
				Attributes: map[string]schema.Attribute{
					InfraAlertConfigFieldTimeThresholdTimeWindow: schema.Int64Attribute{
						Optional:    true,
						Computed:    true,
						Description: InfraAlertConfigDescTimeWindow,
						Default:     int64default.StaticInt64(600000),
					},
				},
			},
		},
	}
}

type infraAlertConfigResource struct {
	metaData resourcehandle.ResourceMetaData
}

func (r *infraAlertConfigResource) MetaData() *resourcehandle.ResourceMetaData {
	return &r.metaData
}

func (r *infraAlertConfigResource) GetRestResource(api client.InstanaAPI) rest.RestResource[*api.InfraAlertConfig] {
	return api.InfraAlertConfigs()
}

func (r *infraAlertConfigResource) SetComputedFields(_ context.Context, _ *tfsdk.Plan) diag.Diagnostics {
	return nil
}

// PostWrite implements resourcehandle.PostWriteHook. The enabled flag is not part of the create/update
// payload of the infra alert config API, therefore the dedicated {id}/enable or {id}/disable endpoint
// is called after create/update whenever the desired value differs from the current value.
func (r *infraAlertConfigResource) PostWrite(ctx context.Context, apiClient client.InstanaAPI, op resourcehandle.Operation, plan *tfsdk.Plan, priorState *tfsdk.State, written *api.InfraAlertConfig) (*api.InfraAlertConfig, diag.Diagnostics) {
	enabled, diags := shared.SyncEnabled(ctx, shared.EnabledSyncParams{
		APIClient:  apiClient,
		BasePath:   api.InfraAlertConfigResourcePath,
		ID:         written.ID,
		Label:      "infra alert config",
		Operation:  string(op),
		Plan:       plan,
		PriorState: priorState,
		APIValue:   written.Enabled,
	})
	written.Enabled = &enabled
	return written, diags
}

// UpdateState updates the Terraform state with data from the API response
func (r *infraAlertConfigResource) UpdateState(ctx context.Context, state *tfsdk.State, plan *tfsdk.Plan, resource *api.InfraAlertConfig) diag.Diagnostics {
	var diags diag.Diagnostics
	var model InfraAlertConfigModel
	if plan != nil {
		diags.Append(plan.Get(ctx, &model)...)
	} else if state != nil {
		diags.Append(state.Get(ctx, &model)...)
	}

	model.ID = types.StringValue(resource.ID)
	model.Name = types.StringValue(resource.Name)
	model.Description = types.StringValue(resource.Description)
	model.Granularity = types.Int64Value(int64(resource.Granularity))

	// Map grace period
	if resource.GracePeriod != nil {
		model.GracePeriod = types.Int64Value(*resource.GracePeriod)
	} else {
		model.GracePeriod = types.Int64Null()
	}

	model.EvaluationType = types.StringValue(string(resource.EvaluationType))
	model.Triggering = types.BoolValue(resource.Triggering)

	// Map rule_logical_operator
	if resource.RuleLogicalOperator != EmptyString {
		model.RuleLogicalOperator = types.StringValue(resource.RuleLogicalOperator)
	} else {
		model.RuleLogicalOperator = types.StringValue(RuleLogicalOperatorAND)
	}
	// enabled is returned by the API but only changed through the enable/disable endpoints.
	// If the API does not return it, preserve the planned/stored value (default: enabled).
	model.Enabled = shared.EnabledToModel(resource.Enabled, model.Enabled)

	// to preserve the existing value in plan/state to handle the value drift
	if model.TagFilter.IsNull() || model.TagFilter.IsUnknown() {
		tagFilter, tagFilterDiags := r.mapTagFilterToModel(resource.TagFilterExpression)
		diags.Append(tagFilterDiags...)
		model.TagFilter = tagFilter
	}

	model.GroupBy = r.mapGroupByToModel(resource.GroupBy)

	alertChannels, alertChannelsDiags := r.mapAlertChannelsToModel(ctx, resource.AlertChannels)
	diags.Append(alertChannelsDiags...)
	model.AlertChannels = alertChannels

	model.TimeThreshold = r.mapTimeThresholdToModel(resource.TimeThreshold)

	customPayloadFields, payloadDiags := shared.CustomPayloadFieldsToTerraform(ctx, resource.CustomerPayloadFields)
	diags.Append(payloadDiags...)
	model.CustomPayloadField = customPayloadFields

	rules, rulesDiags := r.mapRulesToModel(ctx, resource.Rules, model.Rules)
	diags.Append(rulesDiags...)
	model.Rules = rules

	if diags.HasError() {
		return diags
	}

	diags.Append(state.Set(ctx, model)...)
	return diags
}

// mapTagFilterToModel converts API tag filter to model representation
func (r *infraAlertConfigResource) mapTagFilterToModel(tagFilterExpression *tag.TagFilter) (types.String, diag.Diagnostics) {
	var diags diag.Diagnostics

	if tagFilterExpression == nil {
		return types.StringNull(), diags
	}

	tagFilterString, err := tagfilter.MapTagFilterToNormalizedString(tagFilterExpression)
	if err != nil {
		diags.AddError(
			InfraAlertConfigErrMappingTagFilter,
			fmt.Sprintf(InfraAlertConfigErrMappingTagFilterMsg, err),
		)
		return types.StringNull(), diags
	}

	return util.SetStringPointerToState(tagFilterString), diags
}

// mapGroupByToModel converts API group by slice to model representation.
// An empty or nil slice maps to an empty set to match the API default and schema default.
func (r *infraAlertConfigResource) mapGroupByToModel(groupBy []string) types.Set {
	if len(groupBy) == 0 {
		return types.SetValueMust(types.StringType, []attr.Value{})
	}

	groupByElements := make([]attr.Value, len(groupBy))
	for i, groupByValue := range groupBy {
		groupByElements[i] = types.StringValue(groupByValue)
	}
	return types.SetValueMust(types.StringType, groupByElements)
}

// mapAlertChannelsToModel converts API alert channels to model representation
func (r *infraAlertConfigResource) mapAlertChannelsToModel(ctx context.Context, alertChannels map[common.AlertSeverity][]string) (*InfraAlertChannelsModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	// Always return a model structure with null lists to maintain consistency
	// with Terraform's expected schema structure, even when the API returns
	// an empty map. This prevents "inconsistent result after apply" errors
	// when the plan has alert_channels defined but empty.
	if len(alertChannels) == 0 {
		return nil, diags
	}
	alertChannelsModel := &InfraAlertChannelsModel{
		Warning:  types.SetNull(types.StringType),
		Critical: types.SetNull(types.StringType),
	}

	// Only populate the lists if there are actual channels in the API response
	if len(alertChannels) > 0 {
		warningChannels, warningDiags := r.mapSeverityChannelsToModel(ctx, alertChannels, common.WarningSeverity)
		diags.Append(warningDiags...)
		alertChannelsModel.Warning = warningChannels

		criticalChannels, criticalDiags := r.mapSeverityChannelsToModel(ctx, alertChannels, common.CriticalSeverity)
		diags.Append(criticalDiags...)
		alertChannelsModel.Critical = criticalChannels
	}

	return alertChannelsModel, diags
}

// mapSeverityChannelsToModel converts alert channels for a specific severity to model representation
func (r *infraAlertConfigResource) mapSeverityChannelsToModel(ctx context.Context, alertChannels map[common.AlertSeverity][]string, severity common.AlertSeverity) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics

	channels, exists := alertChannels[severity]
	if !exists || len(channels) == 0 {
		return types.SetNull(types.StringType), diags
	}

	channelSet, setDiags := types.SetValueFrom(ctx, types.StringType, channels)
	diags.Append(setDiags...)
	return channelSet, diags
}

// mapTimeThresholdToModel converts API time threshold to model representation
func (r *infraAlertConfigResource) mapTimeThresholdToModel(apiTimeThreshold *api.InfraTimeThreshold) *InfraTimeThresholdModel {
	if apiTimeThreshold == nil {
		return nil
	}

	if apiTimeThreshold.Type != TimeThresholdTypeViolationsInSequence {
		return nil
	}

	return &InfraTimeThresholdModel{
		ViolationsInSequence: &InfraViolationsInSequenceModel{
			TimeWindow: types.Int64Value(apiTimeThreshold.TimeWindow),
		},
	}
}

// mapRulesToModel converts API rules to model representation (list)
func (r *infraAlertConfigResource) mapRulesToModel(ctx context.Context, rules []common.RuleWithThreshold[api.InfraAlertRule], existingRules []InfraRulesModel) ([]InfraRulesModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	if len(rules) == 0 {
		return nil, diags
	}

	result := make([]InfraRulesModel, 0, len(rules))
	for i, apiRule := range rules {
		thresholdRuleModel := r.mapThresholdsToModel(ctx, apiRule.Thresholds)
		metricGroupBy := r.mapMetricGroupByToModel(apiRule.Rule.MetricGroupBy)

		apiTagFilter, tagFilterDiags := r.mapTagFilterToModel(apiRule.Rule.MetricTagFilterExpression)
		diags.Append(tagFilterDiags...)

		// Keep the user's original expression text (to avoid formatting drift) only when it is
		// still equivalent to what the API returned for the rule at the same index. If the API
		// reordered the rules or the value changed remotely, fall back to the API value so a
		// filter is never attached to the wrong rule.
		metricTagFilterExpr := apiTagFilter
		if i < len(existingRules) && existingRules[i].GenericRule != nil {
			existing := existingRules[i].GenericRule.MetricTagFilterExpression
			if !existing.IsNull() && !existing.IsUnknown() && r.tagFilterEquivalent(existing.ValueString(), apiTagFilter) {
				metricTagFilterExpr = existing
			}
		}

		genericRuleModel := &InfraGenericRuleModel{
			MetricName:                types.StringValue(apiRule.Rule.MetricName),
			EntityType:                types.StringValue(apiRule.Rule.EntityType),
			Aggregation:               types.StringValue(string(apiRule.Rule.Aggregation)),
			CrossSeriesAggregation:    types.StringValue(string(apiRule.Rule.CrossSeriesAggregation)),
			Regex:                     types.BoolValue(apiRule.Rule.Regex),
			ThresholdOperator:         types.StringValue(string(apiRule.ThresholdOperator)),
			ThresholdRule:             thresholdRuleModel,
			MetricGroupBy:             metricGroupBy,
			MetricTagFilterExpression: metricTagFilterExpr,
		}

		result = append(result, InfraRulesModel{
			GenericRule: genericRuleModel,
		})
	}

	return result, diags
}

// tagFilterEquivalent reports whether a user-supplied tag filter expression normalizes to the
// same string as the one derived from the API. An unparsable user expression is not equivalent.
func (r *infraAlertConfigResource) tagFilterEquivalent(userExpr string, apiNormalized types.String) bool {
	if apiNormalized.IsNull() {
		return false
	}
	parsed, diags := r.mapModelTagFilterToAPI(types.StringValue(userExpr))
	if diags.HasError() || parsed == nil {
		return false
	}
	userNormalized, err := tagfilter.MapTagFilterToNormalizedString(parsed)
	if err != nil || userNormalized == nil {
		return false
	}
	return *userNormalized == apiNormalized.ValueString()
}

// mapMetricGroupByToModel converts a []string metric group-by to a types.Set.
// An empty or nil slice maps to an empty set to match the API default and schema default.
func (r *infraAlertConfigResource) mapMetricGroupByToModel(metricGroupBy []string) types.Set {
	if len(metricGroupBy) == 0 {
		return types.SetValueMust(types.StringType, []attr.Value{})
	}
	elements := make([]attr.Value, len(metricGroupBy))
	for i, v := range metricGroupBy {
		elements[i] = types.StringValue(v)
	}
	return types.SetValueMust(types.StringType, elements)
}

// mapThresholdsToModel converts API thresholds to model representation
func (r *infraAlertConfigResource) mapThresholdsToModel(ctx context.Context, thresholds map[common.AlertSeverity]common.ThresholdRule) *shared.ThresholdPluginModel {
	thresholdRuleModel := &shared.ThresholdPluginModel{}

	if warningThreshold, hasWarning := thresholds[common.WarningSeverity]; hasWarning {
		thresholdRuleModel.Warning = shared.MapThresholdPluginToState(ctx, &warningThreshold, true)
	}

	if criticalThreshold, hasCritical := thresholds[common.CriticalSeverity]; hasCritical {
		thresholdRuleModel.Critical = shared.MapThresholdPluginToState(ctx, &criticalThreshold, true)
	}

	return thresholdRuleModel
}

// MapStateToDataObject maps Terraform state/plan to API InfraAlertConfig object
func (r *infraAlertConfigResource) MapStateToDataObject(ctx context.Context, plan *tfsdk.Plan, state *tfsdk.State) (*api.InfraAlertConfig, diag.Diagnostics) {
	var diags diag.Diagnostics

	model, modelDiags := r.extractModelFromPlanOrState(ctx, plan, state)
	diags.Append(modelDiags...)
	if diags.HasError() {
		return nil, diags
	}

	infraAlertConfig := &api.InfraAlertConfig{
		ID:             r.extractConfigID(model),
		Name:           model.Name.ValueString(),
		Description:    model.Description.ValueString(),
		Granularity:    common.Granularity(model.Granularity.ValueInt64()),
		EvaluationType: api.InfraAlertEvaluationType(model.EvaluationType.ValueString()),
		Triggering:     model.Triggering.ValueBool(),
	}

	// Map rule_logical_operator
	if !model.RuleLogicalOperator.IsNull() && !model.RuleLogicalOperator.IsUnknown() {
		infraAlertConfig.RuleLogicalOperator = model.RuleLogicalOperator.ValueString()
	} else {
		infraAlertConfig.RuleLogicalOperator = RuleLogicalOperatorAND
	}

	// Map grace period
	if !model.GracePeriod.IsNull() && !model.GracePeriod.IsUnknown() {
		gracePeriod := model.GracePeriod.ValueInt64()
		infraAlertConfig.GracePeriod = &gracePeriod
	}

	tagFilter, tagFilterDiags := r.mapModelTagFilterToAPI(model.TagFilter)
	diags.Append(tagFilterDiags...)
	infraAlertConfig.TagFilterExpression = tagFilter

	groupBy, groupByDiags := r.mapModelGroupByToAPI(ctx, model.GroupBy)
	diags.Append(groupByDiags...)
	infraAlertConfig.GroupBy = groupBy

	alertChannels, alertChannelsDiags := r.mapModelAlertChannelsToAPI(ctx, model.AlertChannels)
	diags.Append(alertChannelsDiags...)
	infraAlertConfig.AlertChannels = alertChannels

	infraAlertConfig.TimeThreshold = r.mapModelTimeThresholdToAPI(model.TimeThreshold)

	customPayloadFields, payloadDiags := r.mapModelCustomPayloadFieldsToAPI(ctx, model.CustomPayloadField)
	diags.Append(payloadDiags...)
	infraAlertConfig.CustomerPayloadFields = customPayloadFields

	rules, rulesDiags := r.mapModelRulesToAPI(ctx, model.Rules)
	diags.Append(rulesDiags...)
	infraAlertConfig.Rules = rules

	return infraAlertConfig, diags
}

// extractModelFromPlanOrState retrieves the InfraAlertConfigModel from plan or state
func (r *infraAlertConfigResource) extractModelFromPlanOrState(ctx context.Context, plan *tfsdk.Plan, state *tfsdk.State) (InfraAlertConfigModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	var model InfraAlertConfigModel

	if plan != nil {
		diags.Append(plan.Get(ctx, &model)...)
	} else if state != nil {
		diags.Append(state.Get(ctx, &model)...)
	}

	return model, diags
}

// extractConfigID extracts the configuration ID from the model
func (r *infraAlertConfigResource) extractConfigID(model InfraAlertConfigModel) string {
	if model.ID.IsNull() {
		return EmptyString
	}
	return model.ID.ValueString()
}

// mapModelTagFilterToAPI converts model tag filter to API representation
func (r *infraAlertConfigResource) mapModelTagFilterToAPI(tagFilter types.String) (*tag.TagFilter, diag.Diagnostics) {
	var diags diag.Diagnostics

	if tagFilter.IsNull() || tagFilter.ValueString() == EmptyString {
		return nil, diags
	}

	tagFilterStr := tagFilter.ValueString()
	parser := tagfilter.NewParser()
	expr, err := parser.Parse(tagFilterStr)
	if err != nil {
		diags.AddError(
			InfraAlertConfigErrParsingTagFilter,
			fmt.Sprintf(InfraAlertConfigErrParsingTagFilterMsg, err),
		)
		return nil, diags
	}

	mapper := tagfilter.NewMapper()
	return mapper.ToAPIModel(expr), diags
}

// mapModelGroupByToAPI converts model group by to API representation
func (r *infraAlertConfigResource) mapModelGroupByToAPI(ctx context.Context, groupBy types.Set) ([]string, diag.Diagnostics) {
	if groupBy.IsNull() || groupBy.IsUnknown() {
		return []string{}, nil
	}

	var groupBySlice []string
	diags := groupBy.ElementsAs(ctx, &groupBySlice, false)
	return groupBySlice, diags
}

// mapModelAlertChannelsToAPI converts model alert channels to API representation
func (r *infraAlertConfigResource) mapModelAlertChannelsToAPI(ctx context.Context, alertChannelsModel *InfraAlertChannelsModel) (map[common.AlertSeverity][]string, diag.Diagnostics) {
	var diags diag.Diagnostics
	alertChannels := make(map[common.AlertSeverity][]string)

	if alertChannelsModel == nil {
		return alertChannels, diags
	}

	// When alert_channels block is defined, always include both severity levels
	// with empty arrays if no channels are specified, to maintain consistency
	warningChannels, warningDiags := r.extractChannelsForSeverity(ctx, alertChannelsModel.Warning)
	diags.Append(warningDiags...)
	if warningChannels == nil {
		warningChannels = []string{}
	}
	alertChannels[common.WarningSeverity] = warningChannels

	criticalChannels, criticalDiags := r.extractChannelsForSeverity(ctx, alertChannelsModel.Critical)
	diags.Append(criticalDiags...)
	if criticalChannels == nil {
		criticalChannels = []string{}
	}
	alertChannels[common.CriticalSeverity] = criticalChannels

	return alertChannels, diags
}

// extractChannelsForSeverity extracts channel IDs from a set for a specific severity
func (r *infraAlertConfigResource) extractChannelsForSeverity(ctx context.Context, channelSet types.Set) ([]string, diag.Diagnostics) {
	var diags diag.Diagnostics

	if channelSet.IsNull() || channelSet.IsUnknown() {
		return nil, diags
	}

	var channels []string
	diags.Append(channelSet.ElementsAs(ctx, &channels, false)...)
	return channels, diags
}

// mapModelTimeThresholdToAPI converts model time threshold to API representation
func (r *infraAlertConfigResource) mapModelTimeThresholdToAPI(timeThresholdModel *InfraTimeThresholdModel) *api.InfraTimeThreshold {
	if timeThresholdModel == nil || timeThresholdModel.ViolationsInSequence == nil {
		return nil
	}

	violationsModel := timeThresholdModel.ViolationsInSequence
	if violationsModel.TimeWindow.IsNull() || violationsModel.TimeWindow.IsUnknown() {
		return nil
	}

	return &api.InfraTimeThreshold{
		Type:       TimeThresholdTypeViolationsInSequence,
		TimeWindow: violationsModel.TimeWindow.ValueInt64(),
	}
}

// mapModelCustomPayloadFieldsToAPI converts model custom payload fields to API representation
func (r *infraAlertConfigResource) mapModelCustomPayloadFieldsToAPI(ctx context.Context, customPayloadField types.List) ([]common.CustomPayloadField[any], diag.Diagnostics) {
	return shared.MapCustomPayloadFieldsToAPIObject(ctx, customPayloadField)
}

// mapModelRulesToAPI converts model rules list to API representation
func (r *infraAlertConfigResource) mapModelRulesToAPI(ctx context.Context, rulesModel []InfraRulesModel) ([]common.RuleWithThreshold[api.InfraAlertRule], diag.Diagnostics) {
	var diags diag.Diagnostics

	if len(rulesModel) == 0 {
		return nil, diags
	}

	result := make([]common.RuleWithThreshold[api.InfraAlertRule], 0, len(rulesModel))
	for i, ruleEntry := range rulesModel {
		if ruleEntry.GenericRule == nil {
			diags.AddError(
				InfraAlertConfigErrMissingGenericRule,
				fmt.Sprintf(InfraAlertConfigErrMissingGenericRuleMsg, i),
			)
			continue
		}
		genericRuleModel := ruleEntry.GenericRule

		metricGroupBy, metricGroupByDiags := r.mapModelMetricGroupByToAPI(ctx, genericRuleModel.MetricGroupBy)
		diags.Append(metricGroupByDiags...)

		metricTagFilterExpr, metricTagFilterDiags := r.mapModelTagFilterToAPI(genericRuleModel.MetricTagFilterExpression)
		diags.Append(metricTagFilterDiags...)

		ruleWithThreshold := common.RuleWithThreshold[api.InfraAlertRule]{
			ThresholdOperator: common.ThresholdOperator(genericRuleModel.ThresholdOperator.ValueString()),
			Rule: api.InfraAlertRule{
				AlertType:                 GenericRuleAlertType,
				MetricName:                genericRuleModel.MetricName.ValueString(),
				EntityType:                genericRuleModel.EntityType.ValueString(),
				Aggregation:               common.Aggregation(genericRuleModel.Aggregation.ValueString()),
				CrossSeriesAggregation:    common.Aggregation(genericRuleModel.CrossSeriesAggregation.ValueString()),
				Regex:                     genericRuleModel.Regex.ValueBool(),
				MetricGroupBy:             metricGroupBy,
				MetricTagFilterExpression: metricTagFilterExpr,
			},
			Thresholds: make(map[common.AlertSeverity]common.ThresholdRule),
		}

		thresholds, thresholdDiags := r.mapModelThresholdsToAPI(ctx, genericRuleModel.ThresholdRule)
		diags.Append(thresholdDiags...)
		ruleWithThreshold.Thresholds = thresholds

		result = append(result, ruleWithThreshold)
	}

	return result, diags
}

// mapModelMetricGroupByToAPI converts the metric_group_by set to a []string
func (r *infraAlertConfigResource) mapModelMetricGroupByToAPI(ctx context.Context, metricGroupBy types.Set) ([]string, diag.Diagnostics) {
	var diags diag.Diagnostics
	if metricGroupBy.IsNull() || metricGroupBy.IsUnknown() {
		return []string{}, diags
	}
	var result []string
	diags.Append(metricGroupBy.ElementsAs(ctx, &result, false)...)
	if result == nil {
		return []string{}, diags
	}
	return result, diags
}

// mapModelThresholdsToAPI converts model thresholds to API representation
func (r *infraAlertConfigResource) mapModelThresholdsToAPI(ctx context.Context, thresholdRuleModel *shared.ThresholdPluginModel) (map[common.AlertSeverity]common.ThresholdRule, diag.Diagnostics) {
	var diags diag.Diagnostics
	thresholds := make(map[common.AlertSeverity]common.ThresholdRule)

	if thresholdRuleModel == nil {
		return thresholds, diags
	}

	if thresholdRuleModel.Warning != nil {
		warningThreshold, warningDiags := shared.MapThresholdRulePluginFromState(ctx, thresholdRuleModel.Warning)
		diags.Append(warningDiags...)
		if warningThreshold != nil {
			thresholds[common.WarningSeverity] = *warningThreshold
		}
	}

	if thresholdRuleModel.Critical != nil {
		criticalThreshold, criticalDiags := shared.MapThresholdRulePluginFromState(ctx, thresholdRuleModel.Critical)
		diags.Append(criticalDiags...)
		if criticalThreshold != nil {
			thresholds[common.CriticalSeverity] = *criticalThreshold
		}
	}

	return thresholds, diags
}

// buildV2RulesSchema returns the v2 schema for the rules field (SingleNestedAttribute),
// required as PriorSchema for the 2→3 state upgrader.
func buildV2RulesSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: InfraAlertConfigDescRules,
		Optional:    true,
		Attributes: map[string]schema.Attribute{
			InfraAlertConfigFieldGenericRule: buildGenericRuleSchema(),
		},
	}
}

// buildV2Schema returns the full v2 schema, used as PriorSchema in the 2→3 state upgrader
// so the framework can decode existing state files that have rules as a single nested object.
func buildV2Schema() schema.Schema {
	s := buildInfraAlertConfigSchema()
	s.Version = 2
	s.Attributes[InfraAlertConfigFieldRules] = buildV2RulesSchema()
	// rule_logical_operator did not exist in v2 state; leaving it in the prior schema
	// would make the upgrader read a null value that is then written back to v3 state.
	delete(s.Attributes, InfraAlertConfigFieldRuleLogicalOperator)
	// enabled did not exist in v2 state either; the upgrader sets it to its default.
	delete(s.Attributes, InfraAlertConfigFieldEnabled)
	return s
}

// infraAlertConfigV2Model is the state model for schema version 2, where rules was a
// SingleNestedAttribute (one object) rather than the v3 ListNestedAttribute (slice).
type infraAlertConfigV2Model struct {
	ID                 types.String             `tfsdk:"id"`
	Name               types.String             `tfsdk:"name"`
	Description        types.String             `tfsdk:"description"`
	TagFilter          types.String             `tfsdk:"tag_filter"`
	GroupBy            types.Set                `tfsdk:"group_by"`
	AlertChannels      *InfraAlertChannelsModel `tfsdk:"alert_channels"`
	Granularity        types.Int64              `tfsdk:"granularity"`
	GracePeriod        types.Int64              `tfsdk:"grace_period"`
	TimeThreshold      *InfraTimeThresholdModel `tfsdk:"time_threshold"`
	CustomPayloadField types.List               `tfsdk:"custom_payload_field"`
	Rules              *InfraRulesModel         `tfsdk:"rules"`
	EvaluationType     types.String             `tfsdk:"evaluation_type"`
	Triggering         types.Bool               `tfsdk:"triggering"`
}

// GetStateUpgraders returns the state upgraders for this resource
func (r *infraAlertConfigResource) GetStateUpgraders(ctx context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		1: resourcehandle.CreateStateUpgraderForVersion(1),
		2: {
			PriorSchema: func() *schema.Schema { s := buildV2Schema(); return &s }(),
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
				// rules changed from SingleNestedAttribute (v2) to ListNestedAttribute (v3).
				// Read the old state into the v2 model, then write the new state using the
				// current model with rules wrapped in a single-element slice.
				var v2State infraAlertConfigV2Model
				resp.Diagnostics.Append(req.State.Get(ctx, &v2State)...)
				if resp.Diagnostics.HasError() {
					return
				}

				newState := InfraAlertConfigModel{
					ID:          v2State.ID,
					Name:        v2State.Name,
					Description: v2State.Description,
					TagFilter:   v2State.TagFilter,
					GroupBy: func() types.Set {
						if v2State.GroupBy.IsNull() || v2State.GroupBy.IsUnknown() {
							return types.SetValueMust(types.StringType, []attr.Value{})
						}
						return v2State.GroupBy
					}(),
					AlertChannels:      v2State.AlertChannels,
					Granularity:        v2State.Granularity,
					GracePeriod:        v2State.GracePeriod,
					TimeThreshold:      v2State.TimeThreshold,
					CustomPayloadField: v2State.CustomPayloadField,
					// v2 state has no rule_logical_operator; use the schema default so the
					// first plan after upgrade does not show a null -> "AND" diff.
					RuleLogicalOperator: types.StringValue(RuleLogicalOperatorAND),
					EvaluationType:      v2State.EvaluationType,
					Triggering:          v2State.Triggering,
					// v2 state has no enabled flag; use the schema default.
					Enabled: types.BoolValue(InfraAlertConfigDefaultEnabled),
				}

				// v2 stored a single rule object; v3 stores a list — wrap it.
				if v2State.Rules != nil {
					newState.Rules = []InfraRulesModel{*v2State.Rules}
				} else {
					newState.Rules = []InfraRulesModel{}
				}

				resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
			},
		},
	}
}
