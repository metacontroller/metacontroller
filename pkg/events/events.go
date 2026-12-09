package events

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	typedcorev1 "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/record"
)

const (
	ReasonStarted     string = "Started"
	ReasonStarting    string = "Starting"
	ReasonStopped     string = "Stopped"
	ReasonStopping    string = "Stopping"
	ReasonSyncError   string = "SyncError"
	ReasonCreateError string = "CreateError"
	// ReasonInvalidChild marks an event about a desired child that breaks a rule.
	ReasonInvalidChild string = "InvalidChild"
	// ReasonParentDeleted marks an event about a parent for which
	// Metacontroller sent a delete request, because the sync hook set
	// deleteParent. The API server accepted the request. The event does not
	// tell that the parent is gone: a finalizer can keep the parent for some
	// time.
	ReasonParentDeleted string = "ParentDeleted"
	// ReasonParentDeleteRefused marks an event about a parent that
	// Metacontroller did not delete, although the sync hook set deleteParent.
	ReasonParentDeleteRefused string = "ParentDeleteRefused"
)

func NewBroadcaster(config *rest.Config, options record.CorrelatorOptions) (record.EventBroadcaster, error) {
	broadcaster := record.NewBroadcasterWithCorrelatorOptions(options)

	clientSet, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	broadcaster.StartRecordingToSink(&typedcorev1.EventSinkImpl{Interface: clientSet.CoreV1().Events(metav1.NamespaceAll)})
	return broadcaster, nil
}
