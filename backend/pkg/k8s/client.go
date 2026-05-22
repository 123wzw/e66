package k8s

import (
	"context"
	"fmt"
	"path/filepath"

	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
	networkingv1 "k8s.io/api/networking/v1"

	"zerotrust-policy-generator/pkg/policy"
)

type Client struct {
	clientset *kubernetes.Clientset
}

func NewClient() (*Client, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		var kubeconfig string
		if home := homedir.HomeDir(); home != "" {
			kubeconfig = filepath.Join(home, ".kube", "config")
		}
		config, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
		if err != nil {
			return nil, err
		}
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}

	return &Client{clientset: clientset}, nil
}

func (c *Client) GetPods(ctx context.Context, namespace string) ([]*policy.PodInfo, error) {
	pods, err := c.clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	var result []*policy.PodInfo
	for _, pod := range pods.Items {
		if pod.Status.PodIP == "" {
			continue
		}
		result = append(result, &policy.PodInfo{
			Name:      pod.Name,
			Namespace: pod.Namespace,
			Labels:    pod.Labels,
			IP:        pod.Status.PodIP,
		})
	}
	return result, nil
}

func (c *Client) GetAllPods(ctx context.Context) ([]*policy.PodInfo, error) {
	return c.GetPods(ctx, "")
}

func (c *Client) GetServices(ctx context.Context, namespace string) ([]*policy.ServiceInfo, error) {
	services, err := c.clientset.CoreV1().Services(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	var result []*policy.ServiceInfo
	for _, svc := range services.Items {
		if svc.Spec.ClusterIP == "" || svc.Spec.ClusterIP == "None" {
			continue
		}
		var ports []int32
		for _, port := range svc.Spec.Ports {
			ports = append(ports, port.Port)
		}
		result = append(result, &policy.ServiceInfo{
			Name:      svc.Name,
			Namespace: svc.Namespace,
			Labels:    svc.Labels,
			IP:        svc.Spec.ClusterIP,
			Ports:     ports,
		})
	}
	return result, nil
}

func (c *Client) GetAllServices(ctx context.Context) ([]*policy.ServiceInfo, error) {
	return c.GetServices(ctx, "")
}

func (c *Client) ApplyNetworkPolicy(ctx context.Context, np *networkingv1.NetworkPolicy) error {
	existing, err := c.clientset.NetworkingV1().NetworkPolicies(np.Namespace).Get(
		ctx, np.Name, metav1.GetOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			_, err = c.clientset.NetworkingV1().NetworkPolicies(np.Namespace).Create(
				ctx, np, metav1.CreateOptions{})
			return err
		}
		return err
	}

	np.ResourceVersion = existing.ResourceVersion
	_, err = c.clientset.NetworkingV1().NetworkPolicies(np.Namespace).Update(
		ctx, np, metav1.UpdateOptions{})
	return err
}

func (c *Client) DeleteNetworkPolicy(ctx context.Context, namespace, name string) error {
	return c.clientset.NetworkingV1().NetworkPolicies(namespace).Delete(
		ctx, name, metav1.DeleteOptions{})
}

func (c *Client) GetNetworkPolicies(ctx context.Context, namespace string) ([]*networkingv1.NetworkPolicy, error) {
	nps, err := c.clientset.NetworkingV1().NetworkPolicies(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	var result []*networkingv1.NetworkPolicy
	for i := range nps.Items {
		result = append(result, &nps.Items[i])
	}
	return result, nil
}

func (c *Client) GetMockPods() []*policy.PodInfo {
	return []*policy.PodInfo{
		{
			Name: