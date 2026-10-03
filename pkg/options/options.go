// Package options defines per-domain input options for configuration sources.
// Package options 定义各配置域的输入选项与配置来源绑定。
package options

import (
	"fmt"
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

type optionBinding struct {
	key    string
	env    string
	flag   string
	usage  string
	value  any
	target any
}

// bindDefaultsAndEnv registers one domain's typed defaults and explicit environment names.
// bindDefaultsAndEnv 注册单个配置域的类型化默认值与显式环境变量名。
func bindDefaultsAndEnv(v *viper.Viper, bindings []optionBinding) error {
	if v == nil {
		return fmt.Errorf("viper instance is required")
	}
	for _, binding := range bindings {
		v.SetDefault(binding.key, binding.value)
		if err := v.BindEnv(binding.key, binding.env); err != nil {
			return fmt.Errorf("bind environment variable %s: %w", binding.env, err)
		}
	}
	return nil
}

// bindFlags maps user-facing flag names to their configuration keys.
// bindFlags 将面向用户的标志名映射到配置键。
func bindFlags(v *viper.Viper, fs *pflag.FlagSet, bindings []optionBinding) error {
	if v == nil || fs == nil {
		return fmt.Errorf("viper instance and flag set are required")
	}
	for _, binding := range bindings {
		if binding.flag == "" {
			continue
		}
		flag := fs.Lookup(binding.flag)
		if flag == nil {
			return fmt.Errorf("configuration flag %q is not registered", binding.flag)
		}
		if err := v.BindPFlag(binding.key, flag); err != nil {
			return fmt.Errorf("bind flag %s to %s: %w", binding.flag, binding.key, err)
		}
	}
	return nil
}

// addFlags registers typed flags from one domain's field bindings.
// addFlags 根据单个配置域的字段绑定注册类型化标志。
func addFlags(fs *pflag.FlagSet, bindings []optionBinding) {
	for _, binding := range bindings {
		if binding.target == nil {
			continue
		}
		switch target := binding.target.(type) {
		case *string:
			fs.StringVar(target, binding.flag, binding.value.(string), binding.usage)
		case *bool:
			fs.BoolVar(target, binding.flag, binding.value.(bool), binding.usage)
		case *int:
			fs.IntVar(target, binding.flag, binding.value.(int), binding.usage)
		case *float64:
			fs.Float64Var(target, binding.flag, binding.value.(float64), binding.usage)
		case *int64:
			fs.Int64Var(target, binding.flag, binding.value.(int64), binding.usage)
		case *time.Duration:
			fs.DurationVar(target, binding.flag, binding.value.(time.Duration), binding.usage)
		case *[]string:
			fs.StringSliceVar(target, binding.flag, binding.value.([]string), binding.usage)
		default:
			panic(fmt.Sprintf("unsupported option flag target %T for %s", binding.target, binding.flag))
		}
	}
}
