package logalertconfig

import (
	"context"
	"math"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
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

// NewLogAlertConfigResourceHandle creates the resource handle for Log Alert Configuration
func NewLogAlertConfigResourceHandle() resourcehandle.ResourceHandle[*api.LogAlertConfig] {
	return &logAlertConfigResource{
		metaData: resourcehandle.ResourceMetaData{
			ResourceName:  ResourceInstanaLogAlertConfig,
			Schema:        buildLogAlertConfigSchema(),
			SchemaVersion: 2,
		},
	}
}

// buildLogAlertConfigSchema constructs the Terraform schema for the log alert config resource
func buildLogAlertConfigSchema() schema.Schema {
	return schema.Schema{
		Description: LogAlertConfigDescResource,
		Attributes: map[string]schema.Attribute{
			LogAlertConfigFieldID: schema.StringAttribute{
				Computed:    true,
				Description: LogAlertConfigDescID,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			LogAlertConfigFieldName: schema.StringAttribute{
				Required:    true,
				Description: LogAlertConfigDescName,
				Validators: []validator.String{
					stringvalidator.LengthBetween(0, 256),
				},
			},
			LogAlertConfigFieldDescription: schema.StringAttribute{
				Required:    true,
				Description: LogAlertConfigDescDescription,
				Validators: []validator.String{
					stringvalidator.LengthBetween(0, 65536),
				},
			},
			LogAlertConfigFieldGracePeriod: schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Description: LogAlertConfigDescGracePeriod,
			},
			LogAlertConfigFieldEnabled: schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(shared.EnabledDefaultValue),
				Description: LogAlertConfigDescEnabled,
			},
			LogAlertConfigFieldGranularity: schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(int64(common.Granularity600000)),
				Description: LogAlertConfigDescGranularity,
				Validators: []validator.Int64{
					int64validator.OneOf(
						int64(common.Granularity60000),
						int64(common.Granularity300000),
						int64(common.Granularity600000),
						int64(common.Granularity900000),
						int64(common.Granularity1200000),
						int64(common.Granularity1800000),
					),
				},
			},
			LogAlertConfigFieldTagFilter: schema.StringAttribute{
				Optional:    true,
				Description: LogAlertConfigDescTagFilter,
			},
			shared.DefaultCustomPayloadFieldsName: shared.GetCustomPayloadFieldsSchema(),
			LogAlertConfigFieldAlertChannels:      buildAlertChannelsSchema(),
			LogAlertConfigFieldGroupBy:            buildGroupBySchema(),
			LogAlertConfigFieldRules:              buildRulesSchema(),
			LogAlertConfigFieldTimeThreshold:      buildTimeThresholdSchema(),
		},
	}
}

// buildAlertChannelsSchema constructs the schema for alert channels configuration
func buildAlertChannelsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: LogAlertConfigDescAlertChannels,
		Optional:    true,
		Attributes: map[string]schema.Attribute{
			shared.ThresholdFieldWarning: schema.SetAttribute{
				Optional:    true,
				Description: LogAlertConfigDescAlertChannelIDs,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
			shared.ThresholdFieldCritical: schema.SetAttribute{
				Optional:    true,
				Description: LogAlertConfigDescAlertChannelIDs,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
		},
	}
}

// buildGroupBySchema constructs the schema for group by configuration
func buildGroupBySchema() schema.ListNestedAttribute {
	groupByObjectType := types.ObjectType{AttrTypes: map[string]attr.Type{
		LogAlertConfigFieldGroupByTagName: types.StringType,
		LogAlertConfigFieldGroupByKey:     types.StringType,
	}}
	return schema.ListNestedAttribute{
		Description: LogAlertConfigDescGroupBy,
		Optional:    true,
		Computed:    true,
		// An omitted group_by, group_by = [] and an API response without group by are all
		// represented as an empty list, so they never produce a plan difference.
		Default: listdefault.StaticValue(types.ListValueMust(groupByObjectType, []attr.Value{})),
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				LogAlertConfigFieldGroupByTagName: schema.StringAttribute{
					Required:    true,
					Description: LogAlertConfigDescGroupByTagName,
				},
				LogAlertConfigFieldGroupByKey: schema.StringAttribute{
					Optional:    true,
					Computed:    true,
					Description: LogAlertConfigDescGroupByKey,
				},
			},
		},
	}
}

// buildRuleAttributes constructs the attributes of a single rule
func buildRuleAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		LogAlertConfigFieldMetricName: schema.StringAttribute{
			Required:    true,
			Description: LogAlertConfigDescMetricName,
		},
		LogAlertConfigFieldAlertType: schema.StringAttribute{
			Optional:    true,
			Computed:    true,
			Default:     stringdefault.StaticString(LogAlertTypeLogCount),
			Description: LogAlertConfigDescAlertType,
			Validators: []validator.String{
				stringvalidator.OneOf(LogAlertTypeLogCount),
			},
		},
		LogAlertConfigFieldAggregation: schema.StringAttribute{
			Optional:    true,
			Computed:    true,
			Description: LogAlertConfigDescAggregation,
			Validators: []validator.String{
				stringvalidator.OneOf(string(common.SumAggregation)),
			},
		},
		LogAlertConfigFieldThresholdOperator: schema.StringAttribute{
			Optional:    true,
			Computed:    true,
			Description: "The operator to apply for threshold comparison. Supported values: >, >=, <, <=, OUTSIDE (static+adaptive), BETWEEN (static only).",
			Validators: []validator.String{
				stringvalidator.OneOf(">", ">=", "<", "<=", "OUTSIDE", "BETWEEN"),
			},
		},
		LogAlertConfigFieldThreshold: schema.SingleNestedAttribute{
			Description: LogAlertConfigDescThreshold,
			Optional:    true,
			Attributes: map[string]schema.Attribute{
				LogAlertConfigFieldWarning:  shared.StaticAndAdaptiveThresholdAttributeSchema(),
				LogAlertConfigFieldCritical: shared.StaticAndAdaptiveThresholdAttributeSchema(),
			},
		},
	}
}

// buildRulesSchema constructs the schema for rules configuration
func buildRulesSchema() schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Description: LogAlertConfigDescRules,
		Required:    true,
		Validators: []validator.List{
			listvalidator.SizeBetween(LogAlertConfigMinRules, LogAlertConfigMaxRules),
		},
		NestedObject: schema.NestedAttributeObject{
			Attributes: buildRuleAttributes(),
		},
	}
}

// buildTimeThresholdSchema constructs the schema for time threshold configuration
func buildTimeThresholdSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: LogAlertConfigDescTimeThreshold,
		Required:    true,
		Attributes: map[string]schema.Attribute{
			LogAlertConfigFieldTimeThresholdViolationsInSequence: schema.SingleNestedAttribute{
				Description: LogAlertConfigDescViolationsInSequence,
				Required:    true,
				Attributes: map[string]schema.Attribute{
					LogAlertConfigFieldTimeThresholdTimeWindow: schema.Int64Attribute{
						Description: LogAlertConfigDescTimeWindow,
						Optional:    true,
						Computed:    true,
						Default:     int64default.StaticInt64(600000),
						Validators: []validator.Int64{
							timeWindowGranularityValidator{},
						},
					},
				},
			},
		},
	}
}

type timeWindowGranularityValidator struct{}

func (v timeWindowGranularityValidator) Description(ctx context.Context) string {
	return "validates that time_window / granularity is not greater than 12"
}

func (v timeWindowGranularityValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v timeWindowGranularityValidator) ValidateInt64(
	ctx context.Context,
	req validator.Int64Request,
	resp *validator.Int64Response,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	timeWindow := req.ConfigValue.ValueInt64()

	var granularity types.Int64
	resp.Diagnostics.Append(
		req.Config.GetAttribute(ctx, path.Root(LogAlertConfigFieldGranularity), &granularity)...,
	)
	if resp.Diagnostics.HasError() {
		return
	}

	var granularityValue int64 = DefaultGranularity
	if !granularity.IsNull() && !granularity.IsUnknown() {
		granularityValue = granularity.ValueInt64()
	}

	if granularityValue > 0 && (timeWindow/granularityValue) > 12 {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			LogAlertConfigErrInvalidTimeWindow,
			LogAlertConfigErrInvalidTimeWindowMsg,
		)
	}
}

type logAlertConfigResource struct {
	metaData resourcehandle.ResourceMetaData
}

func (r *logAlertConfigResource) MetaData() *resourcehandle.ResourceMetaData {
	return &r.metaData
}

func (r *logAlertConfigResource) GetRestResource(api client.InstanaAPI) rest.RestResource[*api.LogAlertConfig] {
	return api.LogAlertConfigs()
}

func (r *logAlertConfigResource) SetComputedFields(_ context.Context, _ *tfsdk.Plan) diag.Diagnostics {
	return nil
}

// PostWrite implements resourcehandle.PostWriteHook. The enabled flag is not part of the create/update
// payload of the log alert config API, therefore the dedicated {id}/enable or {id}/disable endpoint
// is called after create/update whenever the desired value differs from the current value.
func (r *logAlertConfigResource) PostWrite(ctx context.Context, apiClient client.InstanaAPI, op resourcehandle.Operation, plan *tfsdk.Plan, priorState *tfsdk.State, written *api.LogAlertConfig) (*api.LogAlertConfig, diag.Diagnostics) {
	enabled, diags := shared.SyncEnabled(ctx, shared.EnabledSyncParams{
		APIClient:  apiClient,
		BasePath:   api.LogAlertConfigResourcePath,
		ID:         written.ID,
		Label:      "log alert config",
		Operation:  string(op),
		Plan:       plan,
		PriorState: priorState,
		APIValue:   written.Enabled,
	})
	written.Enabled = &enabled
	return written, diags
}

// UpdateState updates the Terraform state with data from the API response
func (r *logAlertConfigResource) UpdateState(ctx context.Context, state *tfsdk.State, plan *tfsdk.Plan, config *api.LogAlertConfig) diag.Diagnostics {
	var diags diag.Diagnostics

	var model LogAlertConfigModel
	if plan != nil {
		diags.Append(plan.Get(ctx, &model)...)
	} else if state != nil {
		diags.Append(state.Get(ctx, &model)...)
	}

	model.ID = types.StringValue(config.ID)
	model.Name = types.StringValue(config.Name)
	model.Description = types.StringValue(config.Description)
	model.Granularity = types.Int64Value(int64(config.Granularity))
	model.GracePeriod = r.mapGracePeriodToModel(config.GracePeriod)
	model.Enabled = shared.EnabledToModel(config.Enabled, model.Enabled)

	// to preserve the existing value in plan/state to handle the value drift
	if model.TagFilter.IsNull() || model.TagFilter.IsUnknown() {
		tagFilter, tagFilterDiags := r.mapTagFilterToModel(config.TagFilterExpression)
		diags.Append(tagFilterDiags...)
		model.TagFilter = tagFilter
	}

	groupBy, groupByDiags := r.mapGroupByToModel(config.GroupBy)
	diags.Append(groupByDiags...)
	model.GroupBy = groupBy

	alertChannels, alertChannelsDiags := r.mapAlertChannelsToModel(ctx, config.AlertChannels)
	diags.Append(alertChannelsDiags...)
	model.AlertChannels = alertChannels

	model.TimeThreshold = r.mapTimeThresholdToModel(config.TimeThreshold)

	rules, rulesDiags := r.mapRulesToModel(config.Rules)
	diags.Append(rulesDiags...)
	model.Rules = rules

	customPayloadFields, payloadDiags := shared.CustomPayloadFieldsToTerraform(ctx, config.CustomerPayloadFields)
	diags.Append(payloadDiags...)
	model.CustomPayloadFields = customPayloadFields

	if diags.HasError() {
		return diags
	}

	diags.Append(state.Set(ctx, model)...)
	return diags
}

// mapGracePeriodToModel converts grace period to model representation
func (r *logAlertConfigResource) mapGracePeriodToModel(gracePeriod int64) types.Int64 {
	if gracePeriod > 0 {
		return types.Int64Value(gracePeriod)
	}
	return types.Int64Null()
}

// mapTagFilterToModel converts API tag filter to model representation
func (r *logAlertConfigResource) mapTagFilterToModel(tagFilterExpression *tag.TagFilter) (types.String, diag.Diagnostics) {
	var diags diag.Diagnostics

	if tagFilterExpression == nil {
		return types.StringNull(), diags
	}

	normalizedTagFilterString, err := tagfilter.MapTagFilterToNormalizedString(tagFilterExpression)
	if err != nil {
		diags.AddError(
			LogAlertConfigErrNormalizingTagFilter,
			LogAlertConfigErrNormalizingTagFilterMsg+err.Error(),
		)
		return types.StringNull(), diags
	}

	return util.SetStringPointerToState(normalizedTagFilterString), diags
}

// mapGroupByToModel converts API group by to model representation
func (r *logAlertConfigResource) mapGroupByToModel(groupBy []api.GroupByTag) ([]GroupByModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	if len(groupBy) == 0 {
		return []GroupByModel{}, diags
	}

	result := make([]GroupByModel, len(groupBy))
	for i, g := range groupBy {
		result[i] = GroupByModel{
			TagName: types.StringValue(g.TagName),
			Key:     r.mapGroupByKeyToModel(g.Key),
		}
	}

	return result, diags
}

// mapGroupByKeyToModel converts group by key to model representation
func (r *logAlertConfigResource) mapGroupByKeyToModel(key string) types.String {
	if key != EmptyString {
		return types.StringValue(key)
	}
	return types.StringNull()
}

// mapAlertChannelsToModel converts API alert channels to model representation
func (r *logAlertConfigResource) mapAlertChannelsToModel(ctx context.Context, alertChannels map[common.AlertSeverity][]string) (*AlertChannelsModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	if len(alertChannels) == 0 {
		return nil, diags
	}

	model := &AlertChannelsModel{}

	warningChannels, warningDiags := r.mapSeverityChannelsToModel(ctx, alertChannels, common.WarningSeverity)
	diags.Append(warningDiags...)
	model.Warning = warningChannels

	criticalChannels, criticalDiags := r.mapSeverityChannelsToModel(ctx, alertChannels, common.CriticalSeverity)
	diags.Append(criticalDiags...)
	model.Critical = criticalChannels

	return model, diags
}

// mapSeverityChannelsToModel converts alert channels for a specific severity to model representation
func (r *logAlertConfigResource) mapSeverityChannelsToModel(ctx context.Context, alertChannels map[common.AlertSeverity][]string, severity common.AlertSeverity) (types.Set, diag.Diagnostics) {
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
func (r *logAlertConfigResource) mapTimeThresholdToModel(apiTimeThreshold *api.LogTimeThreshold) *TimeThresholdModel {
	if apiTimeThreshold == nil {
		return nil
	}

	if apiTimeThreshold.Type != TimeThresholdTypeViolationsInSequence {
		return nil
	}

	return &TimeThresholdModel{
		ViolationsInSequence: &ViolationsInSequenceModel{
			TimeWindow: types.Int64Value(apiTimeThreshold.TimeWindow),
		},
	}
}

// mapRulesToModel converts API rules to model representation, preserving the API order
func (r *logAlertConfigResource) mapRulesToModel(rules []common.RuleWithThreshold[api.LogAlertRule]) ([]LogAlertRuleModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	if len(rules) == 0 {
		return nil, diags
	}

	result := make([]LogAlertRuleModel, len(rules))
	for i, ruleWithThreshold := range rules {
		rule := ruleWithThreshold.Rule
		result[i] = LogAlertRuleModel{
			MetricName:        types.StringValue(rule.MetricName),
			AlertType:         types.StringValue(r.convertAlertTypeToSchema(rule.AlertType)),
			Aggregation:       r.mapAggregationToModel(rule.Aggregation),
			ThresholdOperator: types.StringValue(string(ruleWithThreshold.ThresholdOperator)),
			Threshold:         r.mapThresholdsToModel(ruleWithThreshold.Thresholds),
		}
	}

	return result, diags
}

// convertAlertTypeToSchema converts API alert type to schema format
func (r *logAlertConfigResource) convertAlertTypeToSchema(alertType string) string {
	if alertType == LogAlertTypeLogCountAPI {
		return LogAlertTypeLogCount
	}
	return alertType
}

// mapAggregationToModel converts aggregation to model representation
func (r *logAlertConfigResource) mapAggregationToModel(aggregation common.Aggregation) types.String {
	if aggregation != EmptyString {
		return types.StringValue(string(aggregation))
	}
	return types.StringValue(string(common.SumAggregation))
}

// mapThresholdsToModel converts API thresholds to model representation
func (r *logAlertConfigResource) mapThresholdsToModel(thresholds map[common.AlertSeverity]common.ThresholdRule) *ThresholdModel {
	thresholdModel := &ThresholdModel{}

	if warningThreshold, hasWarning := thresholds[common.WarningSeverity]; hasWarning {
		thresholdModel.Warning = r.createThresholdModel(warningThreshold)
	}

	if criticalThreshold, hasCritical := thresholds[common.CriticalSeverity]; hasCritical {
		thresholdModel.Critical = r.createThresholdModel(criticalThreshold)
	}

	return thresholdModel
}

// createThresholdModel creates a threshold model from API threshold rule
func (r *logAlertConfigResource) createThresholdModel(threshold common.ThresholdRule) *shared.ThresholdTypeModel {
	// Handle adaptive baseline
	if threshold.Type == "adaptiveBaseline" {
		return &shared.ThresholdTypeModel{
			AdaptiveBaseline: &shared.AdaptiveBaselineModel{
				DeviationFactor: util.SetFloat64PointerToState(threshold.DeviationFactor),
				Adaptability:    util.SetFloat64PointerToState(threshold.Adaptability),
				Seasonality:     types.StringValue(string(*threshold.Seasonality)),
			},
		}
	}

	// Default to static threshold. Point-value operators carry value; range operators
	// (BETWEEN / OUTSIDE) carry upper_bound + lower_bound and a nil value.
	if threshold.Value == nil && threshold.UpperBound == nil && threshold.LowerBound == nil {
		return nil
	}

	return &shared.ThresholdTypeModel{
		Static: &shared.StaticTypeModel{
			Value:      roundFloat64Ptr(threshold.Value),
			UpperBound: roundFloat64Ptr(threshold.UpperBound),
			LowerBound: roundFloat64Ptr(threshold.LowerBound),
		},
	}
}

// roundFloat64Ptr converts a *float64 to types.Float64 rounded to 2 decimal places to avoid
// floating-point precision issues. Returns null when the pointer is nil.
func roundFloat64Ptr(v *float64) types.Float64 {
	if v == nil {
		return types.Float64Null()
	}
	formatted := strconv.FormatFloat(*v, 'f', 2, 64)
	parsed, _ := strconv.ParseFloat(formatted, 64)
	return types.Float64Value(parsed)
}

// MapStateToDataObject maps Terraform state/plan to API LogAlertConfig object
func (r *logAlertConfigResource) MapStateToDataObject(ctx context.Context, plan *tfsdk.Plan, state *tfsdk.State) (*api.LogAlertConfig, diag.Diagnostics) {
	var diags diag.Diagnostics

	model, modelDiags := r.extractModelFromPlanOrState(ctx, plan, state)
	diags.Append(modelDiags...)
	if diags.HasError() {
		return nil, diags
	}

	config := &api.LogAlertConfig{
		ID:          r.extractConfigID(model),
		Name:        model.Name.ValueString(),
		Description: model.Description.ValueString(),
		Granularity: r.extractGranularity(model.Granularity),
		GracePeriod: r.extractGracePeriod(model.GracePeriod),
	}

	tagFilter, tagFilterDiags := r.mapModelTagFilterToAPI(model.TagFilter)
	diags.Append(tagFilterDiags...)
	config.TagFilterExpression = tagFilter

	groupBy, groupByDiags := r.mapModelGroupByToAPI(ctx, model.GroupBy)
	diags.Append(groupByDiags...)
	config.GroupBy = groupBy

	alertChannels, alertChannelsDiags := r.mapModelAlertChannelsToAPI(ctx, model.AlertChannels)
	diags.Append(alertChannelsDiags...)
	config.AlertChannels = alertChannels

	config.TimeThreshold = r.mapModelTimeThresholdToAPI(model.TimeThreshold)

	rules, rulesDiags := r.mapModelRulesToAPI(model.Rules)
	diags.Append(rulesDiags...)
	config.Rules = rules

	customPayloadFields, payloadDiags := shared.MapCustomPayloadFieldsToAPIObject(ctx, model.CustomPayloadFields)
	diags.Append(payloadDiags...)
	config.CustomerPayloadFields = customPayloadFields

	return config, diags
}

// extractModelFromPlanOrState retrieves the LogAlertConfigModel from plan or state
func (r *logAlertConfigResource) extractModelFromPlanOrState(ctx context.Context, plan *tfsdk.Plan, state *tfsdk.State) (LogAlertConfigModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	var model LogAlertConfigModel

	if plan != nil {
		diags.Append(plan.Get(ctx, &model)...)
	} else if state != nil {
		diags.Append(state.Get(ctx, &model)...)
	}

	return model, diags
}

// extractConfigID extracts the configuration ID from the model
func (r *logAlertConfigResource) extractConfigID(model LogAlertConfigModel) string {
	if model.ID.IsNull() {
		return EmptyString
	}
	return model.ID.ValueString()
}

// extractGranularity extracts granularity from the model with default value
func (r *logAlertConfigResource) extractGranularity(granularity types.Int64) common.Granularity {
	if !granularity.IsNull() {
		return common.Granularity(granularity.ValueInt64())
	}
	return common.Granularity600000
}

// extractGracePeriod extracts grace period from the model
func (r *logAlertConfigResource) extractGracePeriod(gracePeriod types.Int64) int64 {
	if !gracePeriod.IsNull() {
		return gracePeriod.ValueInt64()
	}
	return 0
}

// mapModelTagFilterToAPI converts model tag filter to API representation
func (r *logAlertConfigResource) mapModelTagFilterToAPI(tagFilter types.String) (*tag.TagFilter, diag.Diagnostics) {
	var diags diag.Diagnostics

	if tagFilter.IsNull() {
		return nil, diags
	}

	parser := tagfilter.NewParser()
	expr, err := parser.Parse(tagFilter.ValueString())
	if err != nil {
		diags.AddError(
			LogAlertConfigErrParsingTagFilter,
			LogAlertConfigErrParsingTagFilterMsg+err.Error(),
		)
		return nil, diags
	}

	mapper := tagfilter.NewMapper()
	return mapper.ToAPIModel(expr), diags
}

// mapModelGroupByToAPI converts model group by to API representation
func (r *logAlertConfigResource) mapModelGroupByToAPI(ctx context.Context, groupByModels []GroupByModel) ([]api.GroupByTag, diag.Diagnostics) {
	var diags diag.Diagnostics

	if len(groupByModels) == 0 {
		return []api.GroupByTag{}, diags
	}

	result := make([]api.GroupByTag, len(groupByModels))
	for i, model := range groupByModels {
		result[i] = api.GroupByTag{
			TagName: model.TagName.ValueString(),
			Key:     r.extractGroupByKey(model.Key),
		}
	}

	return result, diags
}

// extractGroupByKey extracts the group by key from the model
func (r *logAlertConfigResource) extractGroupByKey(key types.String) string {
	if !key.IsNull() {
		return key.ValueString()
	}
	return EmptyString
}

// mapModelAlertChannelsToAPI converts model alert channels to API representation
func (r *logAlertConfigResource) mapModelAlertChannelsToAPI(ctx context.Context, alertChannelsModel *AlertChannelsModel) (map[common.AlertSeverity][]string, diag.Diagnostics) {
	var diags diag.Diagnostics
	alertChannels := make(map[common.AlertSeverity][]string)

	if alertChannelsModel == nil {
		return alertChannels, diags
	}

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

// extractChannelsForSeverity extracts channel IDs from a list for a specific severity
func (r *logAlertConfigResource) extractChannelsForSeverity(ctx context.Context, channelSet types.Set) ([]string, diag.Diagnostics) {
	var diags diag.Diagnostics

	if channelSet.IsNull() || channelSet.IsUnknown() {
		return nil, diags
	}

	var channels []string
	diags.Append(channelSet.ElementsAs(ctx, &channels, false)...)
	return channels, diags
}

// mapModelTimeThresholdToAPI converts model time threshold to API representation
func (r *logAlertConfigResource) mapModelTimeThresholdToAPI(timeThresholdModel *TimeThresholdModel) *api.LogTimeThreshold {
	if timeThresholdModel == nil || timeThresholdModel.ViolationsInSequence == nil {
		return nil
	}

	violationsModel := timeThresholdModel.ViolationsInSequence
	if violationsModel.TimeWindow.IsNull() || violationsModel.TimeWindow.IsUnknown() {
		return nil
	}

	return &api.LogTimeThreshold{
		Type:       TimeThresholdTypeViolationsInSequence,
		TimeWindow: violationsModel.TimeWindow.ValueInt64(),
	}
}

// mapModelRulesToAPI converts model rules to API representation
func (r *logAlertConfigResource) mapModelRulesToAPI(ruleModels []LogAlertRuleModel) ([]common.RuleWithThreshold[api.LogAlertRule], diag.Diagnostics) {
	var diags diag.Diagnostics

	result := make([]common.RuleWithThreshold[api.LogAlertRule], 0, len(ruleModels))
	for _, ruleModel := range ruleModels {
		logAlertRule := api.LogAlertRule{
			MetricName:  ruleModel.MetricName.ValueString(),
			AlertType:   r.convertAlertTypeToAPI(ruleModel.AlertType.ValueString()),
			Aggregation: r.extractAggregation(ruleModel.Aggregation),
		}

		thresholdOperator := common.ThresholdOperator(ruleModel.ThresholdOperator.ValueString())
		thresholdMap, thresholdDiags := r.mapModelThresholdsToAPI(ruleModel.Threshold)
		diags.Append(thresholdDiags...)

		result = append(result, common.RuleWithThreshold[api.LogAlertRule]{
			ThresholdOperator: thresholdOperator,
			Rule:              logAlertRule,
			Thresholds:        thresholdMap,
		})
	}

	return result, diags
}

// convertAlertTypeToAPI converts schema alert type to API format
func (r *logAlertConfigResource) convertAlertTypeToAPI(alertType string) string {
	if alertType == LogAlertTypeLogCount {
		return LogAlertTypeLogCountAPI
	}
	return alertType
}

// extractAggregation extracts aggregation from the model
func (r *logAlertConfigResource) extractAggregation(aggregation types.String) common.Aggregation {
	if !aggregation.IsNull() {
		return common.Aggregation(aggregation.ValueString())
	}
	return EmptyString
}

// mapModelThresholdsToAPI converts model thresholds to API representation
func (r *logAlertConfigResource) mapModelThresholdsToAPI(thresholdModel *ThresholdModel) (map[common.AlertSeverity]common.ThresholdRule, diag.Diagnostics) {
	var diags diag.Diagnostics
	thresholdMap := make(map[common.AlertSeverity]common.ThresholdRule)

	if thresholdModel == nil {
		return thresholdMap, diags
	}

	if thresholdModel.Warning != nil {
		warningRule, warningDiags := r.convertThresholdModelToAPI(thresholdModel.Warning)
		diags.Append(warningDiags...)
		if warningRule != nil {
			thresholdMap[common.WarningSeverity] = *warningRule
		}
	}

	if thresholdModel.Critical != nil {
		criticalRule, criticalDiags := r.convertThresholdModelToAPI(thresholdModel.Critical)
		diags.Append(criticalDiags...)
		if criticalRule != nil {
			thresholdMap[common.CriticalSeverity] = *criticalRule
		}
	}

	return thresholdMap, diags
}

// convertThresholdModelToAPI converts a threshold model to API representation
func (r *logAlertConfigResource) convertThresholdModelToAPI(threshold *shared.ThresholdTypeModel) (*common.ThresholdRule, diag.Diagnostics) {
	var diags diag.Diagnostics

	if threshold == nil {
		return nil, diags
	}

	// Handle static threshold
	if threshold.Static != nil {
		static := threshold.Static

		// Range operators (BETWEEN / OUTSIDE): upper_bound + lower_bound, value stays nil
		if !static.UpperBound.IsNull() && !static.UpperBound.IsUnknown() {
			upperBound := math.Round(static.UpperBound.ValueFloat64()*100) / 100
			lowerBound := math.Round(static.LowerBound.ValueFloat64()*100) / 100
			return &common.ThresholdRule{
				Type:       ThresholdTypeStatic,
				UpperBound: &upperBound,
				LowerBound: &lowerBound,
			}, diags
		}

		if !static.Value.IsNull() {
			rounded := math.Round(static.Value.ValueFloat64()*100) / 100
			return &common.ThresholdRule{
				Type:  ThresholdTypeStatic,
				Value: &rounded,
			}, diags
		}
	}

	// Handle adaptive baseline threshold
	if threshold.AdaptiveBaseline != nil {
		seasonality := common.ThresholdSeasonality(threshold.AdaptiveBaseline.Seasonality.ValueString())
		deviationFactorVal := threshold.AdaptiveBaseline.DeviationFactor.ValueFloat64()
		adaptabilityVal := threshold.AdaptiveBaseline.Adaptability.ValueFloat64()

		// Convert float64 to float32 with rounding
		formatted := strconv.FormatFloat(deviationFactorVal, 'f', 2, 64)
		parsed, _ := strconv.ParseFloat(formatted, 64)
		deviationFactor := float32(parsed)

		formattedAdapt := strconv.FormatFloat(adaptabilityVal, 'f', 2, 64)
		parsedAdapt, _ := strconv.ParseFloat(formattedAdapt, 64)
		adaptability := float32(parsedAdapt)

		return &common.ThresholdRule{
			Type:            "adaptiveBaseline",
			Seasonality:     &seasonality,
			DeviationFactor: &deviationFactor,
			Adaptability:    &adaptability,
		}, diags
	}

	return nil, diags
}

// buildV1RulesSchema returns the v1 schema for the rules field (SingleNestedAttribute),
// required as PriorSchema for the 1→2 state upgrader.
func buildV1RulesSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: LogAlertConfigDescRules,
		Optional:    true,
		Attributes:  buildRuleAttributes(),
	}
}

// buildV1Schema returns the full v1 schema, used as PriorSchema in the 1→2 state upgrader
// so the framework can decode existing state that has rules as a single nested object.
func buildV1Schema() schema.Schema {
	s := buildLogAlertConfigSchema()
	s.Version = 1
	s.Attributes[LogAlertConfigFieldRules] = buildV1RulesSchema()
	// enabled did not exist in v1 state; the upgrader sets it to its default.
	delete(s.Attributes, LogAlertConfigFieldEnabled)
	return s
}

// logAlertConfigV1Model is the state model for schema version 1, where rules was a
// SingleNestedAttribute (one object) rather than the v2 ListNestedAttribute (slice).
type logAlertConfigV1Model struct {
	ID                  types.String        `tfsdk:"id"`
	Name                types.String        `tfsdk:"name"`
	Description         types.String        `tfsdk:"description"`
	AlertChannels       *AlertChannelsModel `tfsdk:"alert_channels"`
	GracePeriod         types.Int64         `tfsdk:"grace_period"`
	GroupBy             []GroupByModel      `tfsdk:"group_by"`
	Granularity         types.Int64         `tfsdk:"granularity"`
	TagFilter           types.String        `tfsdk:"tag_filter"`
	Rules               *LogAlertRuleModel  `tfsdk:"rules"`
	TimeThreshold       *TimeThresholdModel `tfsdk:"time_threshold"`
	CustomPayloadFields types.List          `tfsdk:"custom_payload_field"`
}

// upgradeStateV1ToV2 wraps the single rules object into a one-element list.
func upgradeStateV1ToV2(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
	var v1State logAlertConfigV1Model
	resp.Diagnostics.Append(req.State.Get(ctx, &v1State)...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState := LogAlertConfigModel{
		ID:                  v1State.ID,
		Name:                v1State.Name,
		Description:         v1State.Description,
		AlertChannels:       v1State.AlertChannels,
		GracePeriod:         v1State.GracePeriod,
		GroupBy:             v1State.GroupBy,
		Granularity:         v1State.Granularity,
		TagFilter:           v1State.TagFilter,
		TimeThreshold:       v1State.TimeThreshold,
		CustomPayloadFields: v1State.CustomPayloadFields,
		// v1 state has no enabled flag; use the schema default.
		Enabled: types.BoolValue(shared.EnabledDefaultValue),
	}

	// A null rules object stays null; otherwise wrap it in a one-element list.
	if v1State.Rules != nil {
		newState.Rules = []LogAlertRuleModel{*v1State.Rules}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

// GetStateUpgraders returns the state upgraders for this resource
func (r *logAlertConfigResource) GetStateUpgraders(ctx context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: resourcehandle.CreateStateUpgraderForVersion(0),
		1: {
			PriorSchema:   func() *schema.Schema { s := buildV1Schema(); return &s }(),
			StateUpgrader: upgradeStateV1ToV2,
		},
	}
}
